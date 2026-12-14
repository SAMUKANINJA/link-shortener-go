// LinkPulse UI: plain JavaScript, no build step. Everything goes through the JSON API.
"use strict";

const T = {
  en: {
    language: "Language", title: "Short links with honest click stats",
    subtitle: "Paste a long address, get a short one, and see who clicks, from where and on which device. Bots are kept out of the numbers.",
    keyTitle: "API key needed", keyHelp: "This server was started with API_KEY. Enter it to continue. It stays in this tab only.", keySave: "Use key",
    urlLabel: "Long address", slugLabel: "Custom slug (optional)", expiryLabel: "Expires",
    never: "Never", day1: "In 1 day", days7: "In 7 days", days30: "In 30 days", shorten: "Shorten",
    copy: "Copy", copied: "Copied", yourLinks: "Your links", refresh: "Refresh",
    empty: "No links yet. Shorten your first address above.", stats: "Clicks",
    last7: "Last 7 days", last30: "Last 30 days", last90: "Last 90 days", pick: "Pick a link to see its clicks.",
    clicks: "clicks", unique: "unique visitors", bots: "bot hits ignored", referrers: "Referrers", devices: "Devices",
    direct: "Direct / unknown", desktop: "Desktop", mobile: "Mobile", nothing: "No clicks in this period.",
    footer: "Single Go binary · SQLite · no tracking cookies",
    created: "Short link created.", deleted: "Link deleted.", del: "Delete", confirmDel: "Delete {slug}? Its clicks go too.",
    expired: "expired", expires: "expires {date}", clickCount: "{n} clicks",
    errNetwork: "Could not reach the server.", errRate: "Too many requests. Try again in {s}s.",
    url_required: "Enter the address to shorten.", url_too_long: "That address is too long.",
    url_invalid: "That is not a valid web address.", url_scheme_not_allowed: "Only http and https addresses work.",
    url_has_credentials: "Remove the user name and password from the address.",
    url_private_host: "Private, local and numeric hosts are not allowed.", url_points_to_shortener: "That address already points here.",
    slug_invalid: "Slugs use 3 to 32 letters, digits, - or _.", slug_reserved: "That slug is reserved.", slug_taken: "That slug is already in use.",
    expiry_invalid: "Pick a valid expiry.", unauthorized: "The API key was not accepted."
  },
  pt: {
    language: "Idioma", title: "Links curtos com estatísticas de clique honestas",
    subtitle: "Cole um endereço longo, receba um curto e veja quem clica, de onde e em qual aparelho. Robôs ficam fora dos números.",
    keyTitle: "Chave da API necessária", keyHelp: "Este servidor foi iniciado com API_KEY. Digite a chave para continuar. Ela fica só nesta aba.", keySave: "Usar chave",
    urlLabel: "Endereço longo", slugLabel: "Apelido próprio (opcional)", expiryLabel: "Expira",
    never: "Nunca", day1: "Em 1 dia", days7: "Em 7 dias", days30: "Em 30 dias", shorten: "Encurtar",
    copy: "Copiar", copied: "Copiado", yourLinks: "Seus links", refresh: "Atualizar",
    empty: "Nenhum link ainda. Encurte o primeiro endereço acima.", stats: "Cliques",
    last7: "Últimos 7 dias", last30: "Últimos 30 dias", last90: "Últimos 90 dias", pick: "Escolha um link para ver os cliques.",
    clicks: "cliques", unique: "visitantes únicos", bots: "acessos de robôs ignorados", referrers: "Origens", devices: "Aparelhos",
    direct: "Direto / desconhecido", desktop: "Computador", mobile: "Celular", nothing: "Nenhum clique neste período.",
    footer: "Um único binário Go · SQLite · sem cookies de rastreamento",
    created: "Link curto criado.", deleted: "Link apagado.", del: "Apagar", confirmDel: "Apagar {slug}? Os cliques também vão.",
    expired: "expirado", expires: "expira em {date}", clickCount: "{n} cliques",
    errNetwork: "Não foi possível falar com o servidor.", errRate: "Muitas requisições. Tente de novo em {s}s.",
    url_required: "Digite o endereço a encurtar.", url_too_long: "Esse endereço é longo demais.",
    url_invalid: "Esse não é um endereço web válido.", url_scheme_not_allowed: "Só endereços http e https funcionam.",
    url_has_credentials: "Tire o usuário e a senha do endereço.",
    url_private_host: "Hosts privados, locais e numéricos não são aceitos.", url_points_to_shortener: "Esse endereço já aponta para cá.",
    slug_invalid: "Use de 3 a 32 letras, números, - ou _.", slug_reserved: "Esse apelido é reservado.", slug_taken: "Esse apelido já está em uso.",
    expiry_invalid: "Escolha uma validade válida.", unauthorized: "A chave da API não foi aceita."
  },
  es: {
    language: "Idioma", title: "Enlaces cortos con estadísticas de clics honestas",
    subtitle: "Pega una dirección larga, obtén una corta y mira quién hace clic, desde dónde y con qué dispositivo. Los bots quedan fuera de los números.",
    keyTitle: "Se necesita la clave de la API", keyHelp: "Este servidor se inició con API_KEY. Escríbela para continuar. Solo queda en esta pestaña.", keySave: "Usar clave",
    urlLabel: "Dirección larga", slugLabel: "Alias propio (opcional)", expiryLabel: "Caduca",
    never: "Nunca", day1: "En 1 día", days7: "En 7 días", days30: "En 30 días", shorten: "Acortar",
    copy: "Copiar", copied: "Copiado", yourLinks: "Tus enlaces", refresh: "Actualizar",
    empty: "Aún no hay enlaces. Acorta tu primera dirección arriba.", stats: "Clics",
    last7: "Últimos 7 días", last30: "Últimos 30 días", last90: "Últimos 90 días", pick: "Elige un enlace para ver sus clics.",
    clicks: "clics", unique: "visitantes únicos", bots: "visitas de bots ignoradas", referrers: "Orígenes", devices: "Dispositivos",
    direct: "Directo / desconocido", desktop: "Ordenador", mobile: "Móvil", nothing: "No hay clics en este periodo.",
    footer: "Un solo binario Go · SQLite · sin cookies de rastreo",
    created: "Enlace corto creado.", deleted: "Enlace eliminado.", del: "Eliminar", confirmDel: "¿Eliminar {slug}? Sus clics también se borran.",
    expired: "caducado", expires: "caduca el {date}", clickCount: "{n} clics",
    errNetwork: "No se pudo contactar con el servidor.", errRate: "Demasiadas solicitudes. Inténtalo de nuevo en {s}s.",
    url_required: "Escribe la dirección que quieres acortar.", url_too_long: "Esa dirección es demasiado larga.",
    url_invalid: "No es una dirección web válida.", url_scheme_not_allowed: "Solo funcionan direcciones http y https.",
    url_has_credentials: "Quita el usuario y la contraseña de la dirección.",
    url_private_host: "No se aceptan hosts privados, locales o numéricos.", url_points_to_shortener: "Esa dirección ya apunta aquí.",
    slug_invalid: "Usa de 3 a 32 letras, números, - o _.", slug_reserved: "Ese alias está reservado.", slug_taken: "Ese alias ya está en uso.",
    expiry_invalid: "Elige una caducidad válida.", unauthorized: "La clave de la API no fue aceptada."
  }
};

const $ = (id) => document.getElementById(id);
const LANGS = Object.keys(T);
let lang = pickLang();
let selected = null;
let apiKey = sessionStorage.getItem("linkpulse.key") || "";

function pickLang() {
  const saved = localStorage.getItem("linkpulse.lang");
  if (LANGS.includes(saved)) return saved;
  const nav = (navigator.language || "en").slice(0, 2).toLowerCase();
  return LANGS.includes(nav) ? nav : "en";
}

function t(key, vars = {}) {
  let s = (T[lang] && T[lang][key]) || T.en[key] || key;
  for (const [k, v] of Object.entries(vars)) s = s.replace("{" + k + "}", v);
  return s;
}

function applyLang() {
  document.documentElement.lang = lang === "pt" ? "pt-BR" : lang;
  $("lang").value = lang;
  document.querySelectorAll("[data-i18n]").forEach((el) => { el.textContent = t(el.dataset.i18n); });
}

class ApiError extends Error {
  constructor(status, code, message, retryAfter) {
    super(message);
    this.status = status; this.code = code; this.retryAfter = retryAfter;
  }
}

async function api(method, path, body) {
  const headers = { Accept: "application/json" };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (apiKey) headers.Authorization = "Bearer " + apiKey;
  let res;
  try {
    res = await fetch(path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
  } catch {
    throw new ApiError(0, "network", t("errNetwork"));
  }
  if (res.status === 204) return null;
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const code = (data.error && data.error.code) || "internal";
    if (res.status === 401) $("key-panel").classList.remove("hidden");
    throw new ApiError(res.status, code, (data.error && data.error.message) || res.statusText, res.headers.get("Retry-After"));
  }
  return data;
}

function errorText(err) {
  if (err.status === 429) return t("errRate", { s: err.retryAfter || "1" });
  if (T.en[err.code]) return t(err.code);
  return err.message;
}

function say(msg, kind = "") {
  const el = $("form-msg");
  el.textContent = msg;
  el.className = "msg " + kind;
}

function fmtDate(iso) {
  return new Date(iso).toLocaleDateString(lang === "pt" ? "pt-BR" : lang, { day: "2-digit", month: "short", year: "numeric" });
}

function el(tag, cls, text) {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text !== undefined) e.textContent = text;
  return e;
}

async function copy(text, button) {
  try {
    await navigator.clipboard.writeText(text);
    const old = button.textContent;
    button.textContent = t("copied");
    setTimeout(() => { button.textContent = old; }, 1200);
  } catch { /* clipboard blocked: the link is still visible to copy by hand */ }
}

// ---- links ----

async function loadLinks() {
  try {
    const data = await api("GET", "/api/links?limit=100");
    renderList(data.items);
  } catch (err) {
    if (err.status !== 401) say(errorText(err), "error");
  }
}

function renderList(items) {
  const list = $("list");
  list.replaceChildren();
  $("empty").classList.toggle("hidden", items.length > 0);
  for (const link of items) {
    const li = el("li");
    li.tabIndex = 0;
    li.dataset.slug = link.slug;
    if (link.slug === selected) li.classList.add("active");
    li.append(el("span", "slug", "/" + link.slug), el("span", "target", link.url));

    const meta = el("span", "meta");
    if (link.expired) meta.append(el("span", "badge gone", t("expired")));
    else if (link.expiresAt) meta.append(el("span", "badge gone", t("expires", { date: fmtDate(link.expiresAt) })));
    meta.append(el("span", "badge", t("clickCount", { n: link.clicks })));

    const copyBtn = el("button", "ghost", t("copy"));
    copyBtn.type = "button";
    copyBtn.addEventListener("click", (e) => { e.stopPropagation(); copy(link.shortUrl, copyBtn); });
    const delBtn = el("button", "ghost danger", t("del"));
    delBtn.type = "button";
    delBtn.addEventListener("click", (e) => { e.stopPropagation(); removeLink(link.slug); });
    meta.append(copyBtn, delBtn);
    li.append(meta);

    const open = () => selectLink(link);
    li.addEventListener("click", open);
    li.addEventListener("keydown", (e) => { if (e.key === "Enter") open(); });
    list.append(li);
  }
}

async function removeLink(slug) {
  if (!confirm(t("confirmDel", { slug: "/" + slug }))) return;
  try {
    await api("DELETE", "/api/links/" + encodeURIComponent(slug));
    if (selected === slug) { selected = null; showStats(null); }
    say(t("deleted"), "ok");
    loadLinks();
  } catch (err) {
    say(errorText(err), "error");
  }
}

async function selectLink(link) {
  selected = link.slug;
  document.querySelectorAll("#list li").forEach((li) => li.classList.toggle("active", li.dataset.slug === selected));
  $("stats-slug").textContent = "/" + link.slug;
  $("stats-url").textContent = link.url;
  await loadStats();
}

// ---- stats ----

async function loadStats() {
  if (!selected) return;
  try {
    const st = await api("GET", "/api/links/" + encodeURIComponent(selected) + "/stats?days=" + $("days").value);
    showStats(st);
  } catch (err) {
    say(errorText(err), "error");
  }
}

function showStats(st) {
  $("stats").classList.toggle("hidden", !st);
  $("stats-empty").classList.toggle("hidden", !!st);
  if (!st) return;
  $("k-clicks").textContent = st.clicks;
  $("k-unique").textContent = st.uniqueVisitors;
  $("k-bots").textContent = st.botHits;
  drawChart(st.daily);
  drawBars($("referrers"), st.referrers.map((r) => ({ name: r.name === "(direct)" ? t("direct") : r.name, clicks: r.clicks })));
  drawBars($("devices"), st.devices.map((d) => ({ name: t(d.name), clicks: d.clicks })));
}

const SVG = "http://www.w3.org/2000/svg";
function svgEl(tag, attrs) {
  const e = document.createElementNS(SVG, tag);
  for (const [k, v] of Object.entries(attrs)) e.setAttribute(k, v);
  return e;
}

function drawChart(daily) {
  const svg = $("chart");
  svg.replaceChildren();
  const W = 600, H = 160, top = 10, bottom = 22, left = 28;
  svg.setAttribute("viewBox", `0 0 ${W} ${H}`);
  const maxV = Math.max(1, ...daily.map((d) => d.clicks));
  const plotH = H - top - bottom;
  const step = (W - left) / daily.length;
  const barW = Math.max(2, step * 0.7);

  for (const frac of [0, 0.5, 1]) {
    const y = top + plotH * (1 - frac);
    svg.append(svgEl("line", { class: "grid-line", x1: left, x2: W, y1: y, y2: y }));
    const label = svgEl("text", { class: "axis", x: left - 6, y: y + 3, "text-anchor": "end" });
    label.textContent = Math.round(maxV * frac);
    svg.append(label);
  }

  daily.forEach((d, i) => {
    const h = d.clicks === 0 ? 2 : (d.clicks / maxV) * plotH;
    const x = left + i * step + (step - barW) / 2;
    const bar = svgEl("rect", { class: d.clicks ? "bar" : "bar zero", x, y: top + plotH - h, width: barW, height: h, rx: 2 });
    const tip = svgEl("title", {});
    tip.textContent = `${fmtDate(d.date + "T12:00:00Z")}: ${d.clicks}`;
    bar.append(tip);
    svg.append(bar);
  });

  const every = Math.ceil(daily.length / 6);
  daily.forEach((d, i) => {
    if (i % every !== 0 && i !== daily.length - 1) return;
    const x = left + i * step + step / 2;
    const label = svgEl("text", { class: "axis", x, y: H - 6, "text-anchor": "middle" });
    label.textContent = new Date(d.date + "T12:00:00Z").toLocaleDateString(lang === "pt" ? "pt-BR" : lang, { day: "2-digit", month: "2-digit" });
    svg.append(label);
  });
}

function drawBars(ul, rows) {
  ul.replaceChildren();
  if (!rows.length) { ul.append(el("li", "muted", t("nothing"))); return; }
  const top = Math.max(...rows.map((r) => r.clicks));
  for (const r of rows) {
    const li = el("li");
    const label = el("span", "label");
    label.append(el("span", "", r.name), el("strong", "", String(r.clicks)));
    const track = el("span", "track");
    const fill = el("span", "fill");
    fill.style.width = Math.round((r.clicks / top) * 100) + "%";
    track.append(fill);
    li.append(label, track);
    ul.append(li);
  }
}

// ---- wiring ----

$("create").addEventListener("submit", async (e) => {
  e.preventDefault();
  const button = e.submitter || e.target.querySelector("button[type=submit]");
  button.disabled = true;
  say("");
  try {
    const link = await api("POST", "/api/links", {
      url: $("url").value.trim(),
      slug: $("slug").value.trim(),
      expiresInHours: Number($("expiry").value)
    });
    $("result").classList.remove("hidden");
    $("result-link").textContent = link.shortUrl;
    $("result-link").href = link.shortUrl;
    $("url").value = ""; $("slug").value = "";
    say(t("created"), "ok");
    await loadLinks();
    selectLink(link);
  } catch (err) {
    say(errorText(err), "error");
  } finally {
    button.disabled = false;
  }
});

$("result-copy").addEventListener("click", (e) => copy($("result-link").textContent, e.currentTarget));
$("refresh").addEventListener("click", () => { loadLinks(); loadStats(); });
$("days").addEventListener("change", loadStats);
$("lang").addEventListener("change", (e) => {
  lang = e.target.value;
  localStorage.setItem("linkpulse.lang", lang);
  applyLang();
  loadLinks();
  if (selected) loadStats();
});
$("key-form").addEventListener("submit", (e) => {
  e.preventDefault();
  apiKey = $("key").value.trim();
  sessionStorage.setItem("linkpulse.key", apiKey);
  $("key").value = "";
  $("key-panel").classList.add("hidden");
  loadLinks();
});

applyLang();
loadLinks();
