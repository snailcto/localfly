"use strict";
// Only explicitly marked UI strings are translated, never user content.
const I18n = (() => {
  let language = "en", selection = null, messages = {};
  function t(key, values = []) {
    const text = messages[key] ?? key;
    return text.replace(/\{(\d+)\}/g, (match, index) =>
      values[index] === undefined ? match : String(values[index]),
    );
  }
  function translate(root = document) {
    for (const node of root.querySelectorAll("[data-i18n]")) {
      const value = t(node.dataset.i18n);
      if (node.textContent !== value) node.textContent = value;
    }
    for (const attr of ["title", "placeholder", "aria-label"])
      for (const node of root.querySelectorAll(`[data-i18n-${attr}]`)) {
        const value = t(node.getAttribute(`data-i18n-${attr}`));
        if (node.getAttribute(attr) !== value) node.setAttribute(attr, value);
      }
  }
  async function load(setting, system) {
    const key = (setting || "system") + ":" + system;
    if (key === selection) return false;
    const response = await fetch("/api/locale");
    if (!response.ok) throw new Error("Unable to load language resources");
    const result = await response.json();
    language = result.language;
    messages = result.messages;
    selection = key;
    document.documentElement.lang = language;
    translate();
    return true;
  }
  return { t, translate, load, get language() { return language; } };
})();
const t = I18n.t;
