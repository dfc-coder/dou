const decoder = new TextDecoder()

async function handle(request) {
  const response = await dou.http.request(dou.env.get("UPSTREAM_URL"))
  const user = JSON.parse(decoder.decode(response.body))
  return {
    status: 200,
    headers: {
      "Content-Type": "application/json",
    },
    body: JSON.stringify(user),
  }
}

const address = "127.0.0.1:" + dou.env.get("PORT")
dou.http.serve(address, handle)
