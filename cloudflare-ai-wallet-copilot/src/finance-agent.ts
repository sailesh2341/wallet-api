import { DurableObject } from "cloudflare:workers";
import type { Env } from "./index";

type ChatMessage = { role: "user" | "assistant"; content: string; createdAt: string };
type Transaction = { id: string; merchant: string; category: string; amount: number; date: string };

const DEMO_TRANSACTIONS: Transaction[] = [
  { id: "t1", merchant: "FreshMart", category: "Groceries", amount: 2450, date: "2026-12-21" },
  { id: "t2", merchant: "Metro Coffee", category: "Food & Drink", amount: 380, date: "2026-12-21" },
  { id: "t3", merchant: "CityRide", category: "Transport", amount: 260, date: "2026-12-20" },
  { id: "t4", merchant: "StreamBox", category: "Subscriptions", amount: 799, date: "2026-12-19" },
  { id: "t5", merchant: "FreshMart", category: "Groceries", amount: 1820, date: "2026-12-18" },
  { id: "t6", merchant: "StyleHub", category: "Shopping", amount: 3299, date: "2026-12-17" },
  { id: "t7", merchant: "FuelPoint", category: "Transport", amount: 2100, date: "2026-12-16" },
  { id: "t8", merchant: "Noodle House", category: "Food & Drink", amount: 650, date: "2026-12-15" },
  { id: "t9", merchant: "FreshMart", category: "Groceries", amount: 1460, date: "2026-12-13" },
  { id: "t10", merchant: "MovieMax", category: "Entertainment", amount: 950, date: "2026-12-12" }
];

const SYSTEM_PROMPT = `You are PaisaPilot, a practical and friendly personal finance copilot.
Help users understand spending, set budgets, and build healthy money habits.
Use only the transaction and profile data supplied in the context. Never invent balances, transactions, income, or dates.
All amounts are in Indian rupees (INR). Format currency as ₹ with Indian digit grouping.
When asked for calculations, show a short transparent breakdown. Be concise, specific, and non-judgmental.
You are not a financial advisor. Do not recommend specific securities, investments, loans, or financial products.
If information is missing, say what is missing and ask one focused question.
The sample transactions are demo data, not a connected bank account.`;

export class FinanceAgent extends DurableObject<Env> {
  private async getHistory(): Promise<ChatMessage[]> {
    return (await this.ctx.storage.get<ChatMessage[]>("history")) ?? [];
  }

  private async getProfile(): Promise<{ monthlyBudget: number; savingsGoal: number; currency: string }> {
    return (await this.ctx.storage.get("profile")) ?? {
      monthlyBudget: 30000,
      savingsGoal: 10000,
      currency: "INR"
    };
  }

  private async getTransactions(): Promise<Transaction[]> {
    return (await this.ctx.storage.get<Transaction[]>("transactions")) ?? DEMO_TRANSACTIONS;
  }

  async fetch(request: Request): Promise<Response> {
    const url = new URL(request.url);
    if (request.method === "GET" && url.pathname === "/api/history") {
      const [history, profile, transactions] = await Promise.all([
        this.getHistory(), this.getProfile(), this.getTransactions()
      ]);
      return Response.json({ history, profile, transactions });
    }

    if (request.method === "POST" && url.pathname === "/api/profile") {
      const body = await request.json() as Partial<{ monthlyBudget: number; savingsGoal: number }>;
      if (!Number.isFinite(body.monthlyBudget) || !Number.isFinite(body.savingsGoal) ||
          (body.monthlyBudget ?? 0) < 0 || (body.savingsGoal ?? 0) < 0) {
        return Response.json({ error: "Budget and savings goal must be non-negative numbers." }, { status: 400 });
      }
      const profile = { ...(await this.getProfile()), monthlyBudget: body.monthlyBudget!, savingsGoal: body.savingsGoal! };
      await this.ctx.storage.put("profile", profile);
      return Response.json({ profile });
    }

    if (request.method === "POST" && url.pathname === "/api/transactions") {
      const body = await request.json() as Partial<Transaction>;
      if (!body.merchant?.trim() || !body.category?.trim() || !Number.isFinite(body.amount) ||
          (body.amount ?? 0) <= 0) {
        return Response.json({ error: "Merchant, category and a positive amount are required." }, { status: 400 });
      }
      const transactions = await this.getTransactions();
      const transaction: Transaction = {
        id: crypto.randomUUID(), merchant: body.merchant.trim().slice(0, 80),
        category: body.category.trim().slice(0, 40), amount: Math.round(body.amount!),
        date: body.date && /^\d{4}-\d{2}-\d{2}$/.test(body.date) ? body.date : new Date().toISOString().slice(0, 10)
      };
      transactions.unshift(transaction);
      await this.ctx.storage.put("transactions", transactions.slice(0, 200));
      return Response.json({ transaction }, { status: 201 });
    }

    if (request.method === "POST" && url.pathname === "/api/chat") {
      const body = await request.json() as { message?: string };
      const message = body.message?.trim();
      if (!message || message.length > 2000) {
        return Response.json({ error: "Message must contain between 1 and 2,000 characters." }, { status: 400 });
      }

      const [history, profile, transactions] = await Promise.all([
        this.getHistory(), this.getProfile(), this.getTransactions()
      ]);
      const categoryTotals = transactions.reduce<Record<string, number>>((totals, tx) => {
        totals[tx.category] = (totals[tx.category] ?? 0) + tx.amount;
        return totals;
      }, {});
      const totalSpend = transactions.reduce((sum, tx) => sum + tx.amount, 0);
      const context = [
        "USER PROFILE:",
        JSON.stringify(profile),
        "TRANSACTION DATA (demo/sample unless user adds their own):",
        JSON.stringify(transactions),
        "COMPUTED TOTALS:",
        JSON.stringify({ totalSpend, categoryTotals, transactionCount: transactions.length })
      ].join("\n");

      const recentHistory = history.slice(-16).map(({ role, content }) => ({ role, content }));
      const messages = [
        { role: "system" as const, content: SYSTEM_PROMPT + "\n\n" + context },
        ...recentHistory,
        { role: "user" as const, content: message }
      ];

      try {
        const result = await this.env.AI.run("@cf/meta/llama-3.3-70b-instruct-fp8-fast", {
          messages,
          max_tokens: 700,
          temperature: 0.35
        }) as { response?: string };
        const answer = result.response?.trim() || "I couldn't generate a response just now. Please try again.";
        const now = new Date().toISOString();
        const updated: ChatMessage[] = [
          ...history,
          { role: "user", content: message, createdAt: now },
          { role: "assistant", content: answer, createdAt: new Date().toISOString() }
        ].slice(-60);
        await this.ctx.storage.put("history", updated);
        return Response.json({ answer, history: updated });
      } catch (error) {
        console.error("Workers AI request failed", error);
        return Response.json({ error: "The AI service is temporarily unavailable. Please try again." }, { status: 502 });
      }
    }

    if (request.method === "DELETE" && url.pathname === "/api/history") {
      await this.ctx.storage.delete("history");
      return Response.json({ ok: true });
    }

    return Response.json({ error: "Not found" }, { status: 404 });
  }
}