# GeoIP test fixture

`GeoIP2-City-Test.mmdb` is the official MaxMind GeoIP2 City test database, taken
from the `maxmind/MaxMind-DB` repository
(https://github.com/maxmind/MaxMind-DB), path `test-data/GeoIP2-City-Test.mmdb`.

Licence: Apache-2.0 (same as the `maxmind/MaxMind-DB` repository).

It is a tiny hand-written fixture (not a full GeoLite2 database) covering a few
test IPs, so lookups exercise the real MaxMind reader without committing any
licensed GeoIP data.
