/* =====================================================================
 * MunimJi AI — Dual-Mode Theme Switcher & Systematic Menu Config
 * Keeps existing 'classic' look as safe default.
 * Users can toggle between Classic (Old) and any New Theme in 1 click.
 * ===================================================================== */
(function () {
  const STORAGE_KEY = 'munimji_ui_theme_v1';
  const THEMES = [
    { id: 'classic',       label: 'Classic (Old Theme)', dot: '#64748b' },
    { id: 'soft-day',      label: 'Ivory & Terracotta',  dot: '#c26d4a' },
    { id: 'slate-teal',    label: 'Slate Teal & Sand',   dot: '#1d5c63' },
    { id: 'forest-clay',   label: 'Forest & Clay',       dot: '#2e5a44' },
    { id: 'daylight-pro',  label: 'Daylight Pro',        dot: '#1e3a5f' },
    { id: 'abyssal-teal',  label: 'Abyssal Teal (3D)',   dot: '#14b8a6' },
    { id: 'cyber-jade',    label: 'Cyber-Jade Glass',    dot: '#10b981' }
  ];

  // Shared 7-Section Systematic Menu Map (for PC & Mobile alignment)
  window.MUNIMJI_MENU_MAP = [
    { id: 'dashboard', title: 'Dashboard', sub: 'Business Pulse & Charts', mobile: 'Home' },
    { id: 'books', title: 'Registers & Books', sub: 'Sales, Purchase, Day Book, Cash/Bank', mobile: 'Books' },
    { id: 'parties', title: 'Ledgers & Parties', sub: 'Debtors, Creditors, Ageing, Broker', mobile: 'Parties' },
    { id: 'entry', title: 'New Entry / Scan', sub: 'Invoice, Receipt, Payment, OCR Scan', mobile: '+ Entry' },
    { id: 'reports', title: 'Reports & GST', sub: 'P&L, BS, Trial Balance, GSTR-1/2B, Stock', mobile: 'More' },
    { id: 'sync', title: 'Sync & Queue', sub: 'Tally Port 9000, PC Review Queue', mobile: 'More' },
    { id: 'more', title: 'More & Settings', sub: 'Company, FY, Theme, Print, Backup', mobile: 'More' }
  ];

  function applyTheme(themeId) {
    const valid = THEMES.some(t => t.id === themeId) ? themeId : 'classic';
    document.documentElement.setAttribute('data-munim-theme', valid);
    try { localStorage.setItem(STORAGE_KEY, valid); } catch (e) {}
    document.querySelectorAll('.mj-theme-opt').forEach(btn => {
      btn.classList.toggle('active', btn.dataset.themeId === valid);
    });
  }

  function injectSwitcher() {
    if (document.getElementById('mj-theme-switcher-fab')) return;
    const fab = document.createElement('div');
    fab.id = 'mj-theme-switcher-fab';
    fab.innerHTML = `
      <div id="mj-theme-panel">
        <h4>Switch Theme (Old / New)</h4>
        ${THEMES.map(t => `
          <button class="mj-theme-opt" data-theme-id="${t.id}" type="button">
            <span>${t.label}</span>
            <span style="width:10px;height:10px;border-radius:50%;background:${t.dot};display:inline-block;"></span>
          </button>
        `).join('')}
      </div>
      <button id="mj-theme-toggle-btn" type="button">🎨 Theme</button>
    `;
    document.body.appendChild(fab);

    const toggleBtn = document.getElementById('mj-theme-toggle-btn');
    const panel = document.getElementById('mj-theme-panel');
    toggleBtn.addEventListener('click', () => panel.classList.toggle('open'));
    panel.querySelectorAll('.mj-theme-opt').forEach(btn => {
      btn.addEventListener('click', () => {
        applyTheme(btn.dataset.themeId);
        panel.classList.remove('open');
      });
    });
  }

  let saved = 'classic';
  try { saved = localStorage.getItem(STORAGE_KEY) || 'classic'; } catch (e) {}
  applyTheme(saved);

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', injectSwitcher);
  } else {
    injectSwitcher();
  }
})();
