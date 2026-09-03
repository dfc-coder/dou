function handle(request) {
  return {
    status: 200,
    body: "hello",
  }
}

const address = "127.0.0.1:" + dou.env.get("PORT")
dou.http.serve(address, handle)
