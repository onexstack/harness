/**
 * 解析 URL 查询参数
 * @param search - 查询字符串
 * @returns 解析后的对象
 */
export function parseQuery(search: string): Record<string, string> {
  const query: Record<string, string> = {};
  const searchParams = new URLSearchParams(search);

  searchParams.forEach((value, key) => {
    query[key] = value;
  });

  return query;
}

/**
 * 构建查询字符串
 * @param params - 参数对象
 * @returns 查询字符串
 */
export function buildQuery(params: Record<string, string | number | boolean | undefined>): string {
  const searchParams = new URLSearchParams();

  Object.entries(params).forEach(([key, value]) => {
    if (value !== undefined && value !== null) {
      searchParams.append(key, String(value));
    }
  });

  return searchParams.toString();
}

/**
 * 拼接 URL
 * @param base - 基础 URL
 * @param path - 路径
 * @returns 完整 URL
 */
export function joinURL(base: string, path: string): string {
  const baseWithoutTrailingSlash = base.replace(/\/$/, '');
  const pathWithoutLeadingSlash = path.replace(/^\//, '');
  return `${baseWithoutTrailingSlash}/${pathWithoutLeadingSlash}`;
}

/**
 * 添加查询参数到 URL
 * @param url - URL
 * @param params - 参数对象
 * @returns 带查询参数的 URL
 */
export function addQueryToURL(
  url: string,
  params: Record<string, string | number | boolean | undefined>
): string {
  const query = buildQuery(params);
  if (!query) return url;

  const separator = url.includes('?') ? '&' : '?';
  return `${url}${separator}${query}`;
}

/**
 * 判断是否是外部链接
 * @param url - URL
 * @returns 是否是外部链接
 */
export function isExternalURL(url: string): boolean {
  return /^(https?:|mailto:|tel:)/.test(url);
}

/**
 * 获取 URL 中的路径
 * @param url - URL
 * @returns 路径
 */
export function getPathFromURL(url: string): string {
  try {
    const urlObj = new URL(url, 'http://localhost');
    return urlObj.pathname;
  } catch {
    return url;
  }
}

/**
 * 下载文件
 * @param url - 文件 URL
 * @param filename - 文件名
 */
export function downloadFile(url: string, filename?: string): void {
  const link = document.createElement('a');
  link.href = url;
  link.download = filename || '';
  link.style.display = 'none';
  document.body.appendChild(link);
  link.click();
  document.body.removeChild(link);
}

/**
 * 从 Blob 下载文件
 * @param blob - Blob 对象
 * @param filename - 文件名
 */
export function downloadBlob(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob);
  downloadFile(url, filename);
  URL.revokeObjectURL(url);
}
