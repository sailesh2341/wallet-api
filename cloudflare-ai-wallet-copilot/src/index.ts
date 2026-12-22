import { FinanceAgent } from "./finance-agent";

export interface Env {
  AI: Ai;
  FINANCE_AGENT: DurableObjectNamespace<FinanceAgent>;
  ASSETS: Fetcher;
}

const corsHeaders = {
  "Access-Control-Allow-Origin": "*",
  "Access-Control-Allow-Methods": "GET, POST, OPTIONS",
  "Access-Control-Allow-Headers": "Content-Type",
};

function json(data: unknown, status = 200): Response {
  return Response.json(data, { status, headers: corsHeaders });
}

function validSessionId(value: string | null): string | null {
  if (!value || !/^[a-zA-Z0-9_-]{8,80}$/.test(value)) return null;
  return value;
}

export default {
  async fetch(request: Request, env: Env): Promise<Response> {
    const url = new URL(request.url);
    if (url.pathname.startsWith("/api/")) {
      if (request.method === "OPTIONS") return new Response(null, { headers: corsHeaders });
      if (url.pathname === "/api/health" && request.method === "GET") {
        return json({ ok: true, service: "paisa-pilot-ai", model: "@cf/meta/llama-3.3-70b-instruct-fp8-fast" });
      }

      const sessionId = validSessionId(url.searchParams.get("sessionId"));
      if (!sessionId) return json({ error: "A valid sessionId is required." }, 400);

      const id = env.FINANCE_AGENT.idFromName(sessionId);
      const agent = env.FINANCE_AGENT.get(id);
      const forwarded = new Request(new URL(url.pathname + url.search, "https://agent.internal"), request);
      return agent.fetch(forwarded);
    }

    return env.ASSETS.fetch(request);
  },
};

export { FinanceAgent };