# Roadmap

Work not yet done in this module.

- **An error's text leaves out the API key.** `api.Error` with
  `ErrStatusCode` says which URL was called, and an API that takes its key
  in the query, as Alpha Vantage's `apikey`, has it there, so the key ends up
  in every log the error does. So it does in the `*url.Error` a client
  returns where the connection failed. The generated client knows the name
  of the parameter, so it can tell; `cassette.RedactsBodyKey` knows the usual
  ones. Until then, a program that logs these errors has to mask them itself.
