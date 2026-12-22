const sessionId = localStorage.getItem("paisapilot-session") || crypto.randomUUID().replaceAll("-", "");
localStorage.setItem("paisapilot-session", sessionId);
const api = (path) => `/api/${path}?sessionId=${encodeURIComponent(sessionId)}`;
const $ = (id) => document.getElementById(id);
const money = (amount) => new Intl.NumberFormat("en-IN", { style: "currency", currency: "INR", maximumFractionDigits: 0 }).format(amount || 0);
let busy = false;

async function request(path, options = {}) {
  const response = await fetch(api(path), {
    ...options,
    headers: { "Content-Type": "application/json", ...(options.headers || {}) }
  });
  const data = await response.json();
  if (!response.ok) throw new Error(data.error || "Something went wrong");
  return data;
}

function renderMessage(role, content) {
  $("welcome").classList.add("hidden");
  const row = document.createElement("div");
  row.className = `message ${role}`;
  const avatar = document.createElement("div");
  avatar.className = "message-avatar";
  avatar.textContent = role === "assistant" ? "✳" : "S";
  const bubble = document.createElement("div");
  bubble.className = "bubble";
  bubble.textContent = content;
  row.append(avatar, bubble);
  $("messages").append(row);
  $("messages").scrollTop = $("messages").scrollHeight;
  return row;
}

function renderTransactions(transactions = []) {
  const list = $("transaction-list");
  list.replaceChildren();
  const icons = { Groceries: "⌂", "Food & Drink": "◌", Transport: "↗", Subscriptions: "▤", Shopping: "◇", Entertainment: "▷" };
  for (const tx of transactions.slice(0, 6)) {
    const row = document.createElement("div");
    row.className = "transaction";
    const icon = document.createElement("div");
    icon.className = "tx-icon";
    icon.textContent = icons[tx.category] || "₹";
    const info = document.createElement("div");
    info.className = "tx-info";
    const merchant = document.createElement("strong");
    merchant.textContent = tx.merchant;
    const meta = document.createElement("small");
    meta.textContent = `${tx.category} · ${tx.date}`;
    info.append(merchant, meta);
    const amount = document.createElement("div");
    amount.className = "tx-amount";
    amount.textContent = `−${money(tx.amount)}`;
    row.append(icon, info, amount);
    list.append(row);
  }
  if (!transactions.length) list.innerHTML = '<div class="empty-state">No transactions yet. Add your first one above.</div>';
}

function renderOverview(data) {
  const transactions = data.transactions || [];
  const total = transactions.reduce((sum, tx) => sum + tx.amount, 0);
  const budget = data.profile?.monthlyBudget ?? 30000;
  const goal = data.profile?.savingsGoal ?? 10000;
  $("total-spend").textContent = money(total);
  $("monthly-budget").textContent = money(budget);
  $("savings-goal").textContent = money(goal);
  $("budget-input").value = budget;
  $("goal-input").value = goal;
  const percent = budget > 0 ? Math.min(100, total / budget * 100) : 0;
  $("budget-progress").style.width = `${percent}%`;
  $("budget-caption").textContent = `${percent.toFixed(0)}% of tracked spending budget used`;
  renderTransactions(transactions);
}

async function load() {
  try {
    const data = await request("history");
    renderOverview(data);
    for (const message of data.history || []) renderMessage(message.role, message.content);
  } catch (error) {
    renderMessage("assistant", `I couldn't load your workspace: ${error.message}. Please refresh and try again.`);
  }
}

async function sendMessage(text) {
  if (busy || !text.trim()) return;
  busy = true;
  $("send-button").disabled = true;
  renderMessage("user", text.trim());
  $("message-input").value = "";
  const typing = renderMessage("assistant", "Thinking through your numbers…");
  typing.querySelector(".bubble").classList.add("typing");
  try {
    const result = await request("chat", { method: "POST", body: JSON.stringify({ message: text.trim() }) });
    typing.querySelector(".bubble").textContent = result.answer;
    typing.querySelector(".bubble").classList.remove("typing");
  } catch (error) {
    typing.querySelector(".bubble").textContent = error.message;
    typing.querySelector(".bubble").classList.remove("typing");
  } finally {
    busy = false;
    $("send-button").disabled = false;
    $("message-input").focus();
  }
}

$("chat-form").addEventListener("submit", (event) => {
  event.preventDefault();
  sendMessage($("message-input").value);
});
$("message-input").addEventListener("keydown", (event) => {
  if (event.key === "Enter" && !event.shiftKey) {
    event.preventDefault();
    $("chat-form").requestSubmit();
  }
});
document.querySelectorAll("[data-prompt]").forEach((button) => button.addEventListener("click", () => sendMessage(button.dataset.prompt)));

$("save-profile").addEventListener("click", async () => {
  const monthlyBudget = Number($("budget-input").value);
  const savingsGoal = Number($("goal-input").value);
  try {
    const result = await request("profile", { method: "POST", body: JSON.stringify({ monthlyBudget, savingsGoal }) });
    $("monthly-budget").textContent = money(result.profile.monthlyBudget);
    $("savings-goal").textContent = money(result.profile.savingsGoal);
    $("save-feedback").textContent = "Your plan has been saved.";
  } catch (error) {
    $("save-feedback").textContent = error.message;
  }
});

$("add-transaction-toggle").addEventListener("click", () => $("transaction-form").classList.toggle("hidden"));
$("transaction-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  try {
    await request("transactions", {
      method: "POST",
      body: JSON.stringify({
        merchant: $("merchant-input").value,
        category: $("category-input").value,
        amount: Number($("amount-input").value)
      })
    });
    $("transaction-form").reset();
    $("transaction-form").classList.add("hidden");
    const data = await request("history");
    renderOverview(data);
    $("save-feedback").textContent = "Transaction added.";
  } catch (error) {
    $("save-feedback").textContent = error.message;
  }
});

$("clear-chat").addEventListener("click", async () => {
  if (!confirm("Clear this conversation? Your budget and transactions will stay saved.")) return;
  try {
    await request("history", { method: "DELETE" });
    $("messages").replaceChildren();
    $("messages").append($("welcome"));
    $("welcome").classList.remove("hidden");
  } catch (error) {
    alert(error.message);
  }
});
$("show-transactions").addEventListener("click", () => $("transaction-form").classList.remove("hidden"));

load();