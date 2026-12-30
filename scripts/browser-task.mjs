/** Polls an authenticated task until a server-side condition actually holds. */
export async function waitForTask(page, base, id, ready, timeout = 15000) {
  const deadline = Date.now() + timeout;
  let latest;
  while (Date.now() < deadline) {
    const response = await page.request.get(base + "/api/tasks/" + id);
    if (!response.ok())
      throw new Error("Task query failed: " + response.status());
    latest = await response.json();
    if (ready(latest)) return latest;
    await new Promise((resolve) => setTimeout(resolve, 50));
  }
  throw new Error("Task condition timed out: " + JSON.stringify(latest));
}
