const decoder = new TextDecoder()

function handle(request) {
  const input = JSON.parse(decoder.decode(request.body))
  return {
    status: 200,
    headers: {
      "Content-Type": "application/json",
    },
    body: JSON.stringify({
      name: input.name,
      count: input.count + 1,
      active: input.active,
      tags: input.tags,
    }),
  }
}

const address = "127.0.0.1:" + dou.env.get("PORT")
dou.http.serve(address, handle)
