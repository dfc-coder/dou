package runtime

import (
	"bytes"
	"testing"
)

func TestNativePracticalWebCoreJSONUTF8AndStrings(t *testing.T) {
	program := compileNativeHTTPTest(t, `
const encoder = new TextEncoder()
const decoder = new TextDecoder()
const bytes = encoder.encode("á🙂")
console.log(encoder.encoding, decoder.encoding, bytes.length, decoder.decode(bytes))

const value = JSON.parse("{\"name\":\"Dou\",\"items\":[1,true,null]}")
console.log(value.name, value.items[0], value.items[1], value.items[2])
const encoded = JSON.stringify({ name: value.name, count: value.items.length })
const roundtrip = JSON.parse(encoded)
console.log(roundtrip.name, roundtrip.count)

const path = "/users/42"
const parts = path.split("/")
console.log(path.startsWith("/users/"), path.includes("users"), path.endsWith("42"))
console.log(path.slice(0, 6), path.substring(1, 6), parts[1], parts[2])

try {
  JSON.parse("{")
} catch (err) {
  console.log(err.name)
}
`)

	var stdout bytes.Buffer
	if err := RunNative(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	const want = "utf-8 utf-8 6 á🙂\nDou 1 true null\nDou 3\ntrue true true\n/users users users 42\nSyntaxError\n"
	if got := stdout.String(); got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
}

func TestNativeTextDecoderFatalUTF8(t *testing.T) {
	program := compileNativeHTTPTest(t, `
try {
  const decoder = new TextDecoder("utf-8", { fatal: true })
  decoder.decode(new Uint8Array([255]))
} catch (err) {
  console.log(err.name)
}
`)

	var stdout bytes.Buffer
	if err := RunNative(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "TypeError\n" {
		t.Fatalf("stdout = %q, want TypeError", got)
	}
}

func TestNativePracticalWebCoreCRUD(t *testing.T) {
	program := compileNativeHTTPTest(t, `
const users = []
const encoder = new TextEncoder()
const decoder = new TextDecoder()

function jsonResponse(status, value) {
  return {
    status: status,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(value),
  }
}

function findUserIndex(id) {
  for (let i = 0; i < users.length; i++) {
    if (users[i] !== null && users[i].id === id) {
      return i
    }
  }
  return -1
}

async function handle(request) {
  if (request.method === "POST" && request.url === "/users") {
    const input = JSON.parse(decoder.decode(request.body))
    const user = { id: users.length + 1, name: input.name }
    users.push(user)
    return jsonResponse(201, user)
  }

  if (request.method === "GET" && request.url === "/users") {
    const active = []
    for (let i = 0; i < users.length; i++) {
      if (users[i] !== null) {
        active.push(users[i])
      }
    }
    return jsonResponse(200, active)
  }

  const parts = request.url.split("/")
  if (parts.length === 3 && parts[1] === "users") {
    const id = JSON.parse(parts[2])
    const index = findUserIndex(id)

    if (request.method === "GET") {
      if (index < 0) return jsonResponse(404, { error: "not found" })
      return jsonResponse(200, users[index])
    }

    if (request.method === "PUT") {
      if (index < 0) return jsonResponse(404, { error: "not found" })
      const input = JSON.parse(decoder.decode(request.body))
      users[index] = { id: id, name: input.name }
      return jsonResponse(200, users[index])
    }

    if (request.method === "DELETE") {
      if (index < 0) return jsonResponse(404, { error: "not found" })
      users[index] = null
      return { status: 204, body: "" }
    }
  }

  return jsonResponse(404, { error: "not found" })
}

async function main() {
  const server = dou.http.serve("127.0.0.1:0", handle)
  const base = "http://" + server.address

  const createdResponse = await dou.http.request(base + "/users", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: encoder.encode(JSON.stringify({ name: "Ada" })),
  })
  const created = JSON.parse(decoder.decode(createdResponse.body))
  console.log("create", createdResponse.status, created.id, created.name)

  const updatedResponse = await dou.http.request(base + "/users/1", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: encoder.encode(JSON.stringify({ name: "Grace" })),
  })
  const updated = JSON.parse(decoder.decode(updatedResponse.body))
  console.log("update", updatedResponse.status, updated.id, updated.name)

  const fetchedResponse = await dou.http.request(base + "/users/1")
  const fetched = JSON.parse(decoder.decode(fetchedResponse.body))
  console.log("get", fetchedResponse.status, fetched.id, fetched.name)

  const deletedResponse = await dou.http.request(base + "/users/1", { method: "DELETE" })
  console.log("delete", deletedResponse.status)

  const listResponse = await dou.http.request(base + "/users")
  const list = JSON.parse(decoder.decode(listResponse.body))
  console.log("list", listResponse.status, list.length)

  await server.close()
}

main()
`)

	var stdout bytes.Buffer
	if err := runAllowAll(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	const want = "create 201 1 Ada\nupdate 200 1 Grace\nget 200 1 Grace\ndelete 204\nlist 200 0\n"
	if got := stdout.String(); got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
}
