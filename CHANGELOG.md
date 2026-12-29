# Changelog

## Unreleased
- [#125](https://github.com/throttled/throttled/pull/125) Report an unset `RateLimiter` on the deprecated `HTTPRateLimiter` through the `Error` handler instead of panicking
- [#126](https://github.com/throttled/throttled/pull/126) Keep the whole address in `VaryBy.RemoteAddr` keys for a bare IPv6 address, so clients don't share a limit
- [#127](https://github.com/throttled/throttled/pull/127) Never permit a quantity larger than the maximum, even when it is large enough to overflow the increment calculation
- [#128](https://github.com/throttled/throttled/pull/128) Return an error from `NewGCRARateLimiterCtx` and `NewGCRARateLimiter` for a zero rate such as `PerSec(0)` or a nil store instead of panicking. The deprecated `RateLimit` panics during setup for either one, including for a literal `Rate{}`, which it previously treated as one request per second
- [#130](https://github.com/throttled/throttled/pull/130) Say that `MaxBurst` must be greater than or equal to zero, not greater than zero, in the error for a negative value

## 2.16.0 - 2026-12-12
- [#119](https://github.com/throttled/throttled/pull/119) Don't consume a request when a peek loses a compare-and-swap race and retries
- [#120](https://github.com/throttled/throttled/pull/120) Round Redis store TTLs up to whole seconds so a key can't expire before the arrival time it stores and let through extra requests
- [#121](https://github.com/throttled/throttled/pull/121) Add `HTTPRateLimiterCtx.RateLimitWithUnixReset` to opt in to Unix epoch seconds in `X-RateLimit-Reset`.
- [#122](https://github.com/throttled/throttled/pull/122) Make key creation and expiry atomic in the go-redis v6, go-redis v8 and Redigo stores, preserving existing keys' TTLs (requires Redis 2.6.12+)
- [#124](https://github.com/throttled/throttled/pull/124) Report the key's current `Remaining` and `ResetAfter` instead of a full bucket for a request larger than the limit

## 2.15.1 - 2026-11-11
- [#112](https://github.com/throttled/throttled/pull/112) Update `gopkg.in/yaml.v3` to 3.0.1
- [#115](https://github.com/throttled/throttled/pull/115) Prevent panic on unset rate limiter
- [#117](https://github.com/throttled/throttled/pull/117) Make key creation and expiry atomic in the go-redis v9 store, preserving existing keys' TTLs (requires Redis 2.6.12+)

## 2.15.0 - 2025-08-23
* [#108](https://github.com/throttled/throttled/pull/108) Return `RetryAfter` when peeking

## 2.14.0 - 2025-08-22
* [#110](https://github.com/throttled/throttled/pull/110) Setup minimum bound to Go 1.18

## 2.13.0 - 2025-01-23
* [#106](https://github.com/throttled/throttled/pull/106) Use the `RedigoPool` interface in `redigostore.NewCtx`

## 2.12.0 - 2023-06-29
* [#103](https://github.com/throttled/throttled/pull/103) Add store for `redis-go` v9
* [#104](https://github.com/throttled/throttled/pull/104) Drop Go versions 1.13, 1.14, 1.15, 1.16, and 1.17 from build matrix

## 2.11.0 - 2023-04-06
* [#84](https://github.com/throttled/throttled/pull/84) Add store for `redis-go` v8

## 2.10.0 - 2023-03-25
* [#83](https://github.com/throttled/throttled/pull/83) Introduce `context.Context` in function signatures

## 2.9.1 - 2022-02-15
* [`4739991`](https://github.com/throttled/throttled/commit/47399910777c4780f3f48a8a5aa305318d9798ae) Upgrade `golang.org/x/text` to 0.3.7 to address security vulnerability

## 2.9.0 - 2021-07-17
* [#90](https://github.com/throttled/throttled/pull/90) Allow `maxCASAttempts` to be configurable

## 2.8.0 - 2021-06-11
* [#88](https://github.com/throttled/throttled/pull/88) Make `redigostore` compatible with `redisc.Cluster`

## 2.7.2 - 2021-05-18
* [#87](https://github.com/throttled/throttled/pull/87) Upgrade Redigo dependency to 1.8.4

## 2.7.1 - 2020-11-12
* [#81](https://github.com/throttled/throttled/pull/81) Fix statistics calculation when quantity exceeds max burst

## 2.7.0 - 2020-10-09
* [#80](https://github.com/throttled/throttled/pull/80) In `goredisstore`, use `UniversalClient` interface instead of `*Client` implementation (this is backwards compatible)

## 2.6.0 - 2020-08-04
* [#64](https://github.com/throttled/throttled/pull/64) Add `SetTimeNow` to override getting current time to memstore driver
* [#66](https://github.com/throttled/throttled/pull/66) Add `PerDuration` function for getting a perfectly customized `Rate`

## 2.5.0 - 2020-08-02
* [#79](https://github.com/throttled/throttled/pull/79) Import Throttle with `/v2` suffix in the package path

## 2.4.0 - 2020-08-01
* [#78](https://github.com/throttled/throttled/pull/78) Revert upgrade to go-redis V8 (now back on V6)

## 2.3.0 - 2020-08-01
* [#76](https://github.com/throttled/throttled/pull/76) Add basic support for Go Modules

## 2.2.5 - 2020-08-01
* [#67](https://github.com/throttled/throttled/pull/67) Bug fix: Fix TTL in `SetIfNotExistsWithTTL`
* [#74](https://github.com/throttled/throttled/pull/74) Bug fix: Always select DB for Redigo store, even when DB is configured to 0

## 2.2.4 - 2018-11-19
* [#52](https://github.com/throttled/throttled/pull/52) Handle the possibility of `RemoteAddr` without port in `VaryBy`

## 2.2.3 - 2018-11-13
* [#49](https://github.com/throttled/throttled/pull/49) Handle the possibility of an empty `RemoteAddr` in `VaryBy`

## 2.2.2 - 2018-10-18
* [#47](https://github.com/throttled/throttled/pull/47) Don't include origin port in the identifier when using `throttled.VaryBy{RemoteAddr: true}`

## 2.2.1 - 2018-03-21
* [#40](https://github.com/throttled/throttled/pull/40) Replace unmaintained `garyburd/redigo` with `gomodule/redigo`

## 2.2.0 - 2018-03-19
* [#37](https://github.com/throttled/throttled/pull/37) Add `go-redis` support

## 2.1.0 - 2017-10-23
* [#27](https://github.com/throttled/throttled/pull/27) Never assign a Redis key's TTL to zero
* [#32](https://github.com/throttled/throttled/pull/32) Stop using `gopkg.in`

## 2.0.3 - 2015-09-09
* [#15](https://github.com/throttled/throttled/pull/15) Use non-HTTP example for `GCRARateLimiter`

## 2.0.2 - 2015-09-07
* [#14](https://github.com/throttled/throttled/pull/14) Add example demonstrating granular use of `RateLimit`

## 2.0.1 - 2015-09-01
* [#12](https://github.com/throttled/throttled/pull/12) Fix parsing of `TIME` in `redigostore`

## 2.0.0 - 2015-08-28
* [#9](https://github.com/throttled/throttled/pull/9) Substantially rebuild the APIs and implementation of the `throttled` package (wholly not backwards compatible)

(There are other versions, but this is the beginning of `CHANGELOG.md`.)

<!--
# vim: set tw=0:
-->
