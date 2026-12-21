[![Uplink bridges · View the latest CI results](https://raw.githubusercontent.com/UplinkMessenger/Uplink/project-status/bridges.svg)](https://uplinkmessenger.com/tests/?repo=bridges)

[![Bridges CI](https://uplinkmessenger.com/ci-badges/bridges.svg)](https://github.com/UplinkMessenger/bridges/actions/workflows/check.yml?query=branch%3Amain)

Connect other chat networks to Uplink. Each Go helper runs as a separate process.

**[Connect an account](https://uplinkmessenger.com/docs/networks/)  ·  [Networks and licenses](GUIDE.md)  ·  [Helper protocol](ACCOUNT_HELPERS.md)**

Try the Matrix helper with Go installed. Each helper has its own license. [Telegram](telegram/README.md) uses TDLib.

```sh
cd matrix
CGO_ENABLED=0 go test -tags goolm ./...
```
