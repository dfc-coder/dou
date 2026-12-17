const port = Number(Deno.env.get("PORT"))
const upstream = Deno.env.get("UPSTREAM_URL")

Deno.serve({ hostname: "127.0.0.1", port }, async () => {
  const upstreamResponse = await fetch(upstream)
  const user = await upstreamResponse.json()
  return Response.json(user)
})
