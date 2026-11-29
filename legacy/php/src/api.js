/**
 * Thin wrapper around the single POST /api.php endpoint.
 * Throws an Error with the server's error message on failure.
 */
export async function call(action, params = {}) {
  const res = await fetch('/api.php', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ action, ...params }),
  })
  const json = await res.json()
  if (!json.success) throw new Error(json.error)
  return json
}
