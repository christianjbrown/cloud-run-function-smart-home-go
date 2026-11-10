# Cloud Run Function Lib for Go 🐹

[![CI](https://github.com/christianjbrown/cloud-run-function-lib-go/actions/workflows/ci.yml/badge.svg)](https://github.com/christianjbrown/cloud-run-function-lib-go/actions/workflows/ci.yml) ![Coverage](https://img.shields.io/badge/coverage-100%25-brightgreen)

The bits every little [Cloud Run function](https://cloud.google.com/run) needs, so each one only has to write the part that's actually interesting. You hand it a `DataProvider`; it handles the rest:

- 🔐 header authorization (constant-time, so no timing games)
- 🌍 CORS, including letting `localhost` in while you're developing
- 🧊 `Cache-Control`, `Surrogate-Control` and `Surrogate-Key` for the CDN
- 📦 the same JSON envelope on every response, errors and panics included

It's the Go twin of `cloud-run-function-lib-php`, and it answers with exactly the same envelope, so a page calling a function can't tell which language it's talking to.

## 🚀 Using it

```go
type provider struct{}

func (provider) GetData(request *http.Request) (any, error) {
	return map[string]string{"hello": "world"}, nil
}

func init() {
	config, err := cloudrunfunction.NewDefaultConfigTransformer().Transform(cloudrunfunction.NewEnv(os.Environ()))
	if err != nil {
		// Still answer with JSON, just a sad one.
		functions.HTTP("Run", cloudrunfunction.NewStartupFailureHandler(cloudrunfunction.NewDefaultResponder(), nil).ServeHTTP)
		return
	}

	functions.HTTP("Run", cloudrunfunction.New(provider{}, config, os.Stderr).ServeHTTP)
}
```

Return a `cloudrunfunction.NewBadRequestError("...")` for a 400, or a `NewUserFriendlyError("...", cause)` for a 500 whose message is fine to show. Anything else becomes "An unhandled error occurred" and lands in the logs.

## ⚙️ Configuration

All from environment variables:

| Variable | What it does |
| --- | --- |
| `K_REVISION` | Required. Cloud Run sets it; it's the `version` in every response. |
| `REQUIRED_HEADER_KEY` / `REQUIRED_HEADER_VALUE` | Requests must send this header with this value. |
| `ALLOW_UNAUTHENTICATED` | `true` lets requests in when no header is configured. |
| `REQUIRED_ORIGIN` | The CORS origin to allow. |
| `ALLOW_LOCAL_ORIGINS` | `true` echoes back a `localhost` origin. |
| `DEBUG` | `true` shows real error messages (and allows local origins). |
| `USE_CACHE_TTL` | Seconds a response may be cached. |
| `USE_BROWSER_CACHE_TTL` | A separate browser TTL; `0` means always revalidate. |
| `USE_CACHE_BUT_REQUEST_TTL` | `stale-while-revalidate` seconds. |
| `USE_CACHE_IF_ERROR_TTL` | `stale-if-error` seconds. |
| `SURROGATE_KEY` | Tag responses so a CDN can purge them all at once. |

## 📜 The envelope

`openapi/envelopes.yaml` has the `SuccessEnvelope` and `ErrorEnvelope` schemas, and it's embedded as `cloudrunfunction.EnvelopesOpenAPI`. The tests check real responses against it, and a function can check its own spec's copy against it.

## 🧪 Checks

```bash
make check
```

That's gofmt, `go vet`, staticcheck, govulncheck, then the tests with the race detector and a 100% coverage floor. CI runs the same target, and so does `.githooks/pre-push`.

## 📄 License

MIT, see [LICENSE](LICENSE).
