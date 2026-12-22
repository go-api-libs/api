- **Wrap Errors**: Easily wrap underlying errors with API-specific errors to provide more context.
- **Error Identification**: Check and identify the nature of errors using Go's `errors.Is` and `errors.As` functions.
- **Custom Errors**: Define and use custom errors specific to your API needs.
- **Status Code Handling**: Handle and identify errors based on HTTP status codes.
- **Content Type Handling**: Handle errors based on content type mismatches.

For the code openapi-codegen generates, it also holds:

- **`send`**: `send.JSON` and `send.Form` set a request's body, written through a pipe as the request is sent, never
  held whole in memory, and give it a `GetBody` that writes it afresh, so that Go's transport can send the request
  again on a new connection where the server never acted on it, as after a server's GOAWAY. A form gets one only where
  every file can be read again from where it is, as a `*bytes.Reader` or an `*os.File` can; each send then reads its
  own sections of the files and leaves them where they were.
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
  before is used up, and stopping when the loop breaks or at the first error.
