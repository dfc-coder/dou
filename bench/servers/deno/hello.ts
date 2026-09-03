const port = Number(Deno.env.get("PORT"))

Deno.serve({ hostname: "127.0.0.1", port }, () => {
  return new Response("hello", { status: 200 })
})
