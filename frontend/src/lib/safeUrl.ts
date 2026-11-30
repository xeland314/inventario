// Devuelve la URL solo si es segura para usar en href (ruta local de PDFs o http/https).
export function safeHref(url?: string | null): string | undefined {
  if (!url) return undefined;
  if (url.startsWith('/uploads/pdf/')) return url;
  try {
    const u = new URL(url, window.location.origin);
    return u.protocol === 'http:' || u.protocol === 'https:' ? url : undefined;
  } catch {
    return undefined;
  }
}
