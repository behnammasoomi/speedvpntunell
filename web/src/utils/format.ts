/**
 * Utility functions for formatting numbers, bytes, durations, etc.
 */

export function formatBytes(bytes: number, decimals = 2): string {
  if (bytes === 0) return '0 B';
  
  const k = 1024;
  const dm = decimals < 0 ? 0 : decimals;
  const sizes = ['B', 'KB', 'MB', 'GB', 'TB', 'PB'];
  
  const i = Math.floor(Math.log(bytes) / Math.log(k));
  
  return parseFloat((bytes / Math.pow(k, i)).toFixed(dm)) + ' ' + sizes[i];
}

export function formatBits(bits: number, decimals = 2): string {
  if (bits === 0) return '0 bps';
  
  const k = 1000;
  const dm = decimals < 0 ? 0 : decimals;
  const sizes = ['bps', 'Kbps', 'Mbps', 'Gbps', 'Tbps'];
  
  const i = Math.floor(Math.log(bits) / Math.log(k));
  
  return parseFloat((bits / Math.pow(k, i)).toFixed(dm)) + ' ' + sizes[i];
}

export function formatDuration(seconds: number): string {
  if (seconds < 0) return 'N/A';
  
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  const secs = seconds % 60;
  
  const parts = [];
  if (days > 0) parts.push(`${days} روز`);
  if (hours > 0) parts.push(`${hours} ساعت`);
  if (minutes > 0) parts.push(`${minutes} دقیقه`);
  if (secs > 0 || parts.length === 0) parts.push(`${secs} ثانیه`);
  
  return parts.join(' ');
}

export function formatDurationShort(seconds: number): string {
  if (seconds < 0) return 'N/A';
  
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  
  if (days > 0) return `${days}د ${Math.floor((seconds % 86400) / 3600)}س`;
  if (hours > 0) return `${hours}س ${minutes}د`;
  return `${minutes}د`;
}

export function formatNumber(num: number, decimals = 0): string {
  if (num === null || num === undefined || isNaN(num)) return '-';
  return num.toLocaleString('fa-IR', {
    minimumFractionDigits: decimals,
    maximumFractionDigits: decimals,
  });
}

export function formatPercentage(value: number, decimals = 1): string {
  if (value === null || value === undefined || isNaN(value)) return '-';
  return `${value.toFixed(decimals)}%`;
}

export function formatDate(dateString: string | Date): string {
  const date = new Date(dateString);
  if (isNaN(date.getTime())) return '-';
  return date.toLocaleDateString('fa-IR', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  });
}

export function formatDateTime(dateString: string | Date): string {
  const date = new Date(dateString);
  if (isNaN(date.getTime())) return '-';
  return date.toLocaleString('fa-IR', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export function formatRelativeTime(dateString: string | Date): string {
  const date = new Date(dateString);
  if (isNaN(date.getTime())) return '-';
  
  const now = new Date();
  const diffMs = now.getTime() - date.getTime();
  const diffSecs = Math.floor(diffMs / 1000);
  
  if (diffSecs < 60) return 'لحظات پیش';
  if (diffSecs < 3600) return `${Math.floor(diffSecs / 60)} دقیقه پیش`;
  if (diffSecs < 86400) return `${Math.floor(diffSecs / 3600)} ساعت پیش`;
  if (diffSecs < 604800) return `${Math.floor(diffSecs / 86400)} روز پیش`;
  
  return formatDate(date);
}

export function formatSpeed(bytesPerSecond: number): string {
  return formatBits(bytesPerSecond * 8, 2);
}

export function formatLatency(ms: number): string {
  if (ms === null || ms === undefined || isNaN(ms)) return '-';
  if (ms < 1) return `${(ms * 1000).toFixed(0)} µs`;
  if (ms < 1000) return `${ms.toFixed(1)} ms`;
  return `${(ms / 1000).toFixed(2)} s`;
}

export function truncate(str: string, length: number): string {
  if (str.length <= length) return str;
  return str.slice(0, length) + '...';
}

export function getStatusColor(status: string): string {
  switch (status) {
    case 'running':
    case 'online':
    case 'ok':
    case 'success':
      return 'success';
    case 'degraded':
    case 'warning':
      return 'warning';
    case 'error':
    case 'offline':
    case 'failed':
      return 'error';
    case 'stopped':
      return 'default';
    default:
      return 'default';
  }
}

export function getEngineColor(engine: string): string {
  const colors: Record<string, string> = {
    'gre-frp': 'blue',
    'gre-link': 'green',
    'backhaul': 'gold',
    'xray': 'purple',
    'baqer': 'red',
    'spoof': 'default',
    'raket': 'lime',
    'sarab': 'cyan',
  };
  return colors[engine] || 'default';
}

export function getEngineLabel(engine: string): string {
  const labels: Record<string, string> = {
    'gre-frp': 'GRE+FRP',
    'gre-link': 'GRE Link',
    'backhaul': 'Backhaul',
    'xray': 'Xray',
    'baqer': 'باقر',
    'spoof': 'اسپوف',
    'raket': 'راکت',
    'sarab': 'سراب',
  };
  return labels[engine] || engine;
}

export function generateId(prefix: string = 'id'): string {
  return `${prefix}_${Math.random().toString(36).slice(2, 10)}`;
}

export function debounce<T extends (...args: any[]) => any>(
  func: T,
  wait: number
): (...args: Parameters<T>) => void {
  let timeout: ReturnType<typeof setTimeout> | null = null;
  
  return (...args: Parameters<T>) => {
    if (timeout) clearTimeout(timeout);
    timeout = setTimeout(() => func(...args), wait);
  };
}

export function throttle<T extends (...args: any[]) => any>(
  func: T,
  limit: number
): (...args: Parameters<T>) => void {
  let inThrottle = false;
  
  return (...args: Parameters<T>) => {
    if (!inThrottle) {
      func(...args);
      inThrottle = true;
      setTimeout(() => (inThrottle = false), limit);
    }
  };
}

export function parseJSON<T>(json: string, fallback: T): T {
  try {
    return JSON.parse(json);
  } catch {
    return fallback;
  }
}

export function safeJSONStringify(obj: any, fallback = ''): string {
  try {
    return JSON.stringify(obj, null, 2);
  } catch {
    return fallback;
  }
}

export function cloneDeep<T>(obj: T): T {
  return JSON.parse(JSON.stringify(obj));
}

export function isEmpty(obj: any): boolean {
  if (obj === null || obj === undefined) return true;
  if (Array.isArray(obj)) return obj.length === 0;
  if (typeof obj === 'object') return Object.keys(obj).length === 0;
  if (typeof obj === 'string') return obj.trim() === '';
  return false;
}

export function getInitials(name: string): string {
  return name
    .split(' ')
    .map(part => part[0])
    .join('')
    .toUpperCase()
    .slice(0, 2);
}

export function copyToClipboard(text: string): Promise<void> {
  return navigator.clipboard.writeText(text);
}

export function downloadFile(content: string, filename: string, mimeType = 'text/plain'): void {
  const blob = new Blob([content], { type: mimeType });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  document.body.removeChild(a);
  URL.revokeObjectURL(url);
}