/**
 * Normalize and auto-format redemption code as XXXX-XXXX-XXXX-XXXX.
 * Strips spaces, hyphens, and converts lowercase letters to uppercase.
 */
export function formatRedemptionCode(raw: string): string {
  const cleaned = raw.replace(/[^a-zA-Z0-9]/g, '').toUpperCase().slice(0, 16);
  const parts: string[] = [];
  for (let i = 0; i < cleaned.length; i += 4) {
    parts.push(cleaned.slice(i, i + 4));
  }
  return parts.join('-');
}

export function isCompleteRedemptionCode(formatted: string): boolean {
  return /^[A-Z0-9]{4}-[A-Z0-9]{4}-[A-Z0-9]{4}-[A-Z0-9]{4}$/.test(formatted);
}

export function maskPhone(phone: string): string {
  const digits = phone.replace(/\D/g, '');
  if (digits.length !== 11) return phone || '未绑定手机';
  return `${digits.slice(0, 3)}****${digits.slice(7)}`;
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB'];
  let idx = 0;
  let value = bytes;
  while (value >= 1024 && idx < units.length - 1) {
    value /= 1024;
    idx += 1;
  }
  return `${value >= 10 || idx === 0 ? value.toFixed(0) : value.toFixed(1)} ${units[idx]}`;
}

export function formatShortDateTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const mm = String(d.getMonth() + 1).padStart(2, '0');
  const dd = String(d.getDate()).padStart(2, '0');
  const hh = String(d.getHours()).padStart(2, '0');
  const mi = String(d.getMinutes()).padStart(2, '0');
  return `${mm}-${dd} ${hh}:${mi}`;
}

export function makeSvgDataUri(
  headlineRu: string,
  sublineRu: string,
  badgeText: string,
  palette: { bg1: string; bg2: string; accent: string } = {
    bg1: '#EFF4FB',
    bg2: '#DCE7F9',
    accent: '#1A73E8',
  },
): string {
  const esc = (s: string) =>
    s
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;');

  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="900" height="1200" viewBox="0 0 900 1200">
  <defs>
    <linearGradient id="g" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0%" stop-color="${palette.bg1}"/>
      <stop offset="100%" stop-color="${palette.bg2}"/>
    </linearGradient>
    <linearGradient id="prod" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0%" stop-color="#FFFFFF"/>
      <stop offset="100%" stop-color="#E5ECF6"/>
    </linearGradient>
  </defs>
  <rect width="900" height="1200" fill="url(#g)" rx="36"/>
  <circle cx="720" cy="210" r="140" fill="${palette.accent}" fill-opacity="0.08"/>
  <circle cx="180" cy="980" r="190" fill="${palette.accent}" fill-opacity="0.06"/>
  <rect x="64" y="64" rx="28" ry="28" width="240" height="56" fill="${palette.accent}"/>
  <text x="184" y="101" text-anchor="middle" font-family="Inter,Segoe UI,sans-serif" font-size="24" font-weight="700" fill="#FFFFFF">${esc(badgeText)}</text>
  <rect x="255" y="340" width="390" height="530" rx="56" fill="url(#prod)" stroke="${palette.accent}" stroke-opacity="0.22" stroke-width="4"/>
  <rect x="330" y="290" width="240" height="72" rx="22" fill="${palette.accent}" fill-opacity="0.88"/>
  <circle cx="450" cy="605" r="96" fill="${palette.accent}" fill-opacity="0.14"/>
  <text x="450" y="618" text-anchor="middle" font-family="Inter,Segoe UI,sans-serif" font-size="36" font-weight="700" fill="${palette.accent}">OZON 3:4</text>
  <text x="64" y="196" font-family="Inter,Segoe UI,sans-serif" font-size="44" font-weight="700" fill="#1F1F1F">${esc(headlineRu)}</text>
  <text x="64" y="252" font-family="Inter,Segoe UI,sans-serif" font-size="28" font-weight="500" fill="#444746">${esc(sublineRu)}</text>
  <rect x="64" y="1020" width="772" height="108" rx="28" fill="#FFFFFF" fill-opacity="0.86"/>
  <text x="104" y="1085" font-family="Inter,Segoe UI,sans-serif" font-size="26" font-weight="600" fill="#1F1F1F">900 × 1200 px · Стандарт Ozon 3:4</text>
</svg>`;
  return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`;
}
