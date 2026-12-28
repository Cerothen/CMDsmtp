import DOMPurify from 'dompurify';

const REMOTE = /^\s*(https?:)?\/\//i, REMOTE_CSS = /(url\(\s*|@import\s*)(["']|&quot;)?\s*(https?:)?\/\//i;

/**
 * Makes the HTML of a mail safe to look at: no scripts, forms, frames or links that lead anywhere.
 * The server's policy for the frame stops all of that again, so neither relies on the other.
 */
export function cleanMail(html: string, inline: Record<string, string>, images: boolean) {
  let blocked = false;
  const purify = DOMPurify(window);
  purify.addHook('afterSanitizeAttributes', (el) => {
    for (const name of ['href', 'xlink:href']) {
      const to = el.getAttribute(name);
      if (to === null) continue;
      el.removeAttribute(name);
      el.setAttribute('title', to);
    }
    const src = el.getAttribute('src');
    if (src !== null) {
      const id = /^cid:(.+)$/i.exec(src.trim())?.[1];
      const own = id && inline[decode(id)];
      if (own) el.setAttribute('src', own);
      else if (REMOTE.test(src)) { if (!images) { blocked = true; el.removeAttribute('src'); } } else if (!/^data:image\//i.test(src)) el.removeAttribute('src');
    }
    for (const name of ['background', 'style']) if (!images && (name === 'style' ? REMOTE_CSS : REMOTE).test(el.getAttribute(name) ?? '')) blocked = true;
    if (el.nodeName === 'STYLE' && !images && REMOTE_CSS.test(el.textContent ?? '')) blocked = true;
  });
  const clean = purify.sanitize(html, {
    WHOLE_DOCUMENT: true, ALLOW_DATA_ATTR: false, ADD_TAGS: ['style'], USE_PROFILES: { html: true },
    FORBID_TAGS: ['form', 'input', 'button', 'textarea', 'select', 'option', 'dialog', 'audio', 'video', 'source', 'track', 'picture', 'meta', 'link', 'base'],
    FORBID_ATTR: ['srcset', 'action', 'formaction', 'ping', 'target', 'autofocus', 'popover', 'popovertarget'],
  });
  return { html: `<!DOCTYPE html>${clean}`, blocked };
}

const decode = (s: string) => { try { return decodeURIComponent(s); } catch { return s; } };
