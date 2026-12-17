type DouHttpHeaders = {
  [name: string]: string | string[]
}

type DouHttpResponseHeaders = {
  [name: string]: string[]
}

type DouHttpRequestOptions = {
  method?: string
  headers?: DouHttpHeaders
  body?: string | Uint8Array
  timeoutMs?: number
  maxResponseBodyBytes?: number
}

type DouHttpResponse = {
  status: number
  headers: DouHttpResponseHeaders
  body: Uint8Array
}

type DouHttpServerRequest = {
  method: string
  url: string
  host: string
  headers: DouHttpResponseHeaders
  body: Uint8Array
}

type DouHttpServerResponse = {
  status?: number
  headers?: DouHttpHeaders
  body?: string | Uint8Array
}

type DouHttpServeOptions = {
  maxBodyBytes?: number
  maxHeaderBytes?: number
  readHeaderTimeoutMs?: number
  readTimeoutMs?: number
  writeTimeoutMs?: number
  idleTimeoutMs?: number
  requestTimeoutMs?: number
  shutdownTimeoutMs?: number
  maxConcurrentRequests?: number
}

type DouHttpServer = {
  readonly address: string
  close(): Promise<void>
}

interface String {
  readonly length: number
  slice(start?: number, end?: number): string
  substring(start?: number, end?: number): string
  includes(searchString: string, position?: number): boolean
  startsWith(searchString: string, position?: number): boolean
  endsWith(searchString: string, endPosition?: number): boolean
  split(separator?: string, limit?: number): string[]
  trim(): string
  trimStart(): string
  trimEnd(): string
  toUpperCase(): string
  toLowerCase(): string
  indexOf(searchString: string, position?: number): number
  lastIndexOf(searchString: string, position?: number): number
  charAt(index: number): string
  charCodeAt(index: number): number
  at(index: number): string | undefined
  repeat(count: number): string
  concat(...strings: string[]): string
  padStart(maxLength: number, fillString?: string): string
  padEnd(maxLength: number, fillString?: string): string
  replace(searchValue: string | RegExp, replacement: string): string
  replaceAll(searchValue: string | RegExp, replacement: string): string
  match(regexp: RegExp): string[] | null
  search(regexp: RegExp): number
}

declare var JSON: {
  parse(text: string, reviver?: (key: string, value: unknown) => unknown): unknown
  stringify(value: unknown, replacer?: ((key: string, value: unknown) => unknown) | (string | number)[] | null, space?: string | number): string | undefined
}

declare class TextEncoder {
  readonly encoding: "utf-8"
  encode(input?: string): Uint8Array
}

type DouTextDecoderOptions = {
  fatal?: boolean
  ignoreBOM?: boolean
}

declare class TextDecoder {
  constructor(label?: string, options?: DouTextDecoderOptions)
  readonly encoding: "utf-8"
  readonly fatal: boolean
  readonly ignoreBOM: boolean
  decode(input?: Uint8Array): string
}

declare var console: {
  log(...values: unknown[]): void
  warn(...values: unknown[]): void
  error(...values: unknown[]): void
}

declare function setTimeout(callback: (...args: unknown[]) => unknown, milliseconds?: number, ...args: unknown[]): number
declare function clearTimeout(id: number): void
declare function setInterval(callback: (...args: unknown[]) => unknown, milliseconds?: number, ...args: unknown[]): number
declare function clearInterval(id: number): void
declare function queueMicrotask(callback: () => void): void

declare var dou: {
  args: string[]
  env: {
    get(name: string): string | undefined
  }
  sleep(milliseconds: number): Promise<void>
  fs: {
    readText(path: string): Promise<string>
    writeText(path: string, text: string): Promise<void>
    readFile(path: string): Promise<Uint8Array>
    writeFile(path: string, data: Uint8Array): Promise<void>
  }
  http: {
    request(url: string, options?: DouHttpRequestOptions): Promise<DouHttpResponse>
    serve(
      address: string,
      handler: (request: DouHttpServerRequest) => DouHttpServerResponse | Promise<DouHttpServerResponse>,
      options?: DouHttpServeOptions,
    ): DouHttpServer
  }
}
