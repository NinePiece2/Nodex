const markArtwork = `
  <rect x="17" y="17" width="84" height="84" rx="20" fill="#fff"/>
  <path d="M39 79V39l40 40V39" fill="none" stroke="#18181b" stroke-width="7" stroke-linecap="round" stroke-linejoin="round"/>
  <g fill="#16a34a">
    <circle cx="39" cy="39" r="7"/>
    <circle cx="39" cy="79" r="7"/>
    <circle cx="79" cy="39" r="7"/>
    <circle cx="79" cy="79" r="7"/>
  </g>`;

export const nodexMarkSvg = `<svg xmlns="http://www.w3.org/2000/svg" width="96" height="96" viewBox="11 11 96 96">${markArtwork}
</svg>`;

export const nodexLogoSvg = `<svg xmlns="http://www.w3.org/2000/svg" width="265" height="90" viewBox="14 14 265 90" role="img" aria-label="Nodex">
  <style>svg { color: #18181b; } @media (prefers-color-scheme: dark) { svg { color: #f4f4f5; } }</style>${markArtwork}
  <text x="124" y="78" fill="currentColor" font-family="system-ui, -apple-system, sans-serif" font-size="46" font-weight="650" letter-spacing="-2">Nodex</text>
</svg>`;

export const nodexMarkDataUrl = `data:image/svg+xml,${encodeURIComponent(nodexMarkSvg)}`;
