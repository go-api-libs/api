- **Wrap Errors**: Easily wrap underlying errors with API-specific errors to provide more context.
- **Error Identification**: Check and identify the nature of errors using Go's `errors.Is` and `errors.As` functions.
- **Custom Errors**: Define and use custom errors specific to your API needs.
- **Status Code Handling**: Handle and identify errors based on HTTP status codes.
- **Content Type Handling**: Handle errors based on content type mismatches.
- **Deciding to Retry**: `api.RetryAfter` is how long the API asked to wait, by the `Retry-After` header of the response an
  error carries, or, where it was refused with no call left, by the Unix time in `X-RateLimit-Reset`, as GitHub sends, and `api.NotSent` reports whether a failed request certainly never reached the API, so that it is safe
  to send again. What to do about it is yours: a client does not retry.

For the code openapi-codegen generates, it also holds:

- **`send`**: `send.JSON` and `send.Form` set a request's body, written through a pipe as the request is sent, never
  held whole in memory, and give it a `GetBody` that writes it afresh, so that Go's transport can send the request
  again on a new connection where the server never acted on it, as after a server's GOAWAY. A form gets one only where
  every file can be read again from where it is, as a `*bytes.Reader` or an `*os.File` can; each send then reads its
  own sections of the files and leaves them where they were. `send.Reader` sends what an `io.Reader` holds as it is,
  with a `GetBody` and a `Content-Length` where the reader tells them, or the length `send.WithLength` gives it.
  `send.Record` records a request for cassette without reading such a body.
- **`Nullable`**: a member of a request body that is left out, null (`api.Null`) or a value (`api.NotNull`).
- **`KnownEnum`**: fails on a value an enum does not list before a request body is sent, with
  `api.ErrUnknownEnumValue`, while a response may still hold a value the API added.
- **`DecodeLenient`**: a debug-capable client's second try at a response that does not decode as the specification says:
  in debug mode it keeps the call for openapi-enrich to learn from, and decodes it again, ignoring the members the
  specification does not know. A client not in debug mode ignores them the first time, so there the call fails.
- **`server`**: `server.Error`, what an API server answers with: a status code and a message fit to show its client,
  wrapping the error behind it, which stays out of the JSON. `server.Reply` is an answer sent as it is, as a fake of
  another API gives, with the headers it gives.
- **`union`**: decoding and encoding unions and tagged structs.
- **`apitest`**: replaying recorded interactions in generated tests, and `Recording`, which starts the test that records them: only where it is run by itself, as `make record` runs it, and sending only the calls the file has no recording of yet.
- **`jsonld`**: `jsonld.DecodeAll` decodes the JSON-LD a web page carries in its `<script type="application/ld+json">`
  elements into a slice as the page is read, with the HTML tokenizer of `golang.org/x/net/html`, such as a profile
  page's schema.org data; `jsonld.Each` hands each item to a function to decode.
- **`nextflight`**: `nextflight.Read` reads the data a Next.js page is rendered from, the React Server Components
  payload its scripts push, and its JSON-LD with `nextflight.WithJSONLD`, in one pass over the page. `Payload.Member`
  and `Payload.Props` find a value by a member's name or by the client component it is passed to, with its references
  resolved, as JSON to decode. `nextflight.Decode` decodes the values a page carries, each named by a
  `nextflight.Source`, into a struct in one pass; `nextflight.Encode` writes a page that carries them.
- **`paging`**: `paging.Pages` and `paging.Items` yield what an API lists a page at a time, fetching each page as the one
  before is used up, and stopping when the loop breaks or at the first error. `paging.Linked` does so for an API that
  names the next page by a `Link` header with `rel="next"`, following it only on the host the client calls.
