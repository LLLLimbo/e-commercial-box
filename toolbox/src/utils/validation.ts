export const MAX_SINGLE_FILE_BYTES = 20 * 1024 * 1024; // 20 MB
export const MAX_PROJECT_TOTAL_BYTES = 300 * 1024 * 1024; // 300 MB
export const ALLOWED_IMAGE_MIME_TYPES = new Set([
  'image/png',
  'image/jpeg',
  'image/webp',
]);

export function isValidCnPhone(phone: string): boolean {
  return /^1[3-9]\d{9}$/.test(phone.trim());
}

export interface PasswordStrengthResult {
  valid: boolean;
  level: 'empty' | 'weak' | 'medium' | 'strong';
  label: string;
}

export function evaluatePasswordStrength(password: string): PasswordStrengthResult {
  if (!password) {
    return { valid: false, level: 'empty', label: '请输入 8-32 位含字母和数字的密码' };
  }
  const hasLetter = /[a-zA-Z]/.test(password);
  const hasDigit = /\d/.test(password);
  const hasSymbol = /[^a-zA-Z0-9]/.test(password);
  const lenOk = password.length >= 8 && password.length <= 32;

  if (!lenOk || !hasLetter || !hasDigit) {
    return {
      valid: false,
      level: 'weak',
      label: '密码需为 8-32 位，且同时包含字母与数字',
    };
  }
  if (password.length >= 12 && hasSymbol) {
    return { valid: true, level: 'strong', label: '密码强度：高' };
  }
  return { valid: true, level: 'medium', label: '密码强度：中（已符合安全要求）' };
}

export function validateImageUpload(
  file: { name: string; type: string; size: number },
  currentTotalBytes: number,
): string | null {
  if (!ALLOWED_IMAGE_MIME_TYPES.has(file.type)) {
    return `「${file.name}」格式不支持，仅支持 PNG / JPEG / WebP 图片`;
  }
  if (file.size > MAX_SINGLE_FILE_BYTES) {
    return `「${file.name}」超过单张 20MB 上限`;
  }
  if (currentTotalBytes + file.size > MAX_PROJECT_TOTAL_BYTES) {
    return '当前商品素材总大小已超过 300MB 上限';
  }
  return null;
}

const FORBIDDEN_TECHNICAL_TERMS = [
  'system prompt',
  'dispatchedprompt',
  'storyboardprompt',
  'baseurl',
  'rule v13',
  'rule v14',
  'grounding',
];

export function findForbiddenTechnicalLeak(text: string): string | null {
  const lower = text.toLowerCase();
  for (const term of FORBIDDEN_TECHNICAL_TERMS) {
    if (lower.includes(term)) {
      return term;
    }
  }
  return null;
}
