# Changelog

## [0.35.0](https://github.com/sentriz/wrtag/compare/v0.34.0...v0.35.0) (2026-12-26)


### Features

* **lyrics:** identify wrtag to lrclib for higher rate limits ([84e3a45](https://github.com/sentriz/wrtag/commit/84e3a459f68f135b276efeb28fef2d308dfd9f61)), closes [#252](https://github.com/sentriz/wrtag/issues/252)
* **musicbrainz:** prefer front only cover art ([a5e5184](https://github.com/sentriz/wrtag/commit/a5e5184d2d61d69480c5c1a65bf059b079acb515)), closes [#253](https://github.com/sentriz/wrtag/issues/253)
* **normtag:** add more tag alternatives ([0eacd6d](https://github.com/sentriz/wrtag/commit/0eacd6d224d200f40f0389b448035c2e94f83db4))
* **wrtag:** add engineer, performer, and writer tags ([2914b98](https://github.com/sentriz/wrtag/commit/2914b989e0822f5a421f0ec267a9dfe98fb19f43)), closes [#182](https://github.com/sentriz/wrtag/issues/182) [#225](https://github.com/sentriz/wrtag/issues/225)
* **wrtag:** add score-min config option ([#242](https://github.com/sentriz/wrtag/issues/242)) ([0a904f3](https://github.com/sentriz/wrtag/commit/0a904f38f06ac78c629ef76b86b198a21045b766))
* **wrtag:** add work tags ([86f6d1a](https://github.com/sentriz/wrtag/commit/86f6d1a3fb01b7be993ad40a40a863473108d4c5))
* **wrtag:** allow one disc dir in a release with an origin file ([#255](https://github.com/sentriz/wrtag/issues/255)) ([2143d5e](https://github.com/sentriz/wrtag/commit/2143d5e55d1a583f9dd728d4bcb9a1c75df634d5))
* **wrtag:** extend cover-upgrade to support never fetching ([#270](https://github.com/sentriz/wrtag/issues/270)) ([2040b8a](https://github.com/sentriz/wrtag/commit/2040b8a46324d75ed5e4c0c0cc90f5d94b9ba357))
* **wrtag:** keep R128 gain tags by default ([#293](https://github.com/sentriz/wrtag/issues/293)) ([6e41714](https://github.com/sentriz/wrtag/commit/6e4171460930cb3304b70a9ccda1a443d63eabb7))
* **wrtag:** match credits on more specific relation types ([8d9c05e](https://github.com/sentriz/wrtag/commit/8d9c05e3e80682c8a9ae5997d57093951c7dbb61))
* **wrtag:** support glob patterns in `keep-file` ([#248](https://github.com/sentriz/wrtag/issues/248)) ([84ebec6](https://github.com/sentriz/wrtag/commit/84ebec69b4220c8f5422bc7f5aee67cef6eb4f2c))


### Bug Fixes

* **clientutil:** retry a dropped connection in WithRetry ([#277](https://github.com/sentriz/wrtag/issues/277)) ([7ace921](https://github.com/sentriz/wrtag/commit/7ace921fde42406353ab945f957b3b0d059e0e05))
* **coverparse:** never use a spectrogram as the cover ([#268](https://github.com/sentriz/wrtag/issues/268)) ([69e4246](https://github.com/sentriz/wrtag/commit/69e4246b3219bb6d8773739fea9108c8161c6963))
* **coverparse:** only match art type keywords at word start ([#257](https://github.com/sentriz/wrtag/issues/257)) ([0de96df](https://github.com/sentriz/wrtag/commit/0de96dfc568eb59cf0af711346692985b0946f63))
* **docker:** set GOARM from target variant for arm/v6 images ([e8d3978](https://github.com/sentriz/wrtag/commit/e8d39780383aa755894b03fd0f678434aeaae7c8)), closes [#263](https://github.com/sentriz/wrtag/issues/263)
* **lyrics:** read every genius lyrics container and skip the page header ([#269](https://github.com/sentriz/wrtag/issues/269)) ([aed6a30](https://github.com/sentriz/wrtag/commit/aed6a30f105182a698d2ca549093e6e60494cfd7))
* **metadata:** detect the image MIME type in image-write when -mime-type is not set ([e5edc54](https://github.com/sentriz/wrtag/commit/e5edc547d672b0292c71aa3ccd48010c114d6a6f)), closes [#260](https://github.com/sentriz/wrtag/issues/260)
* **musicbrainz:** request work relations ([3676113](https://github.com/sentriz/wrtag/commit/3676113dd833994222ac04e4341855da02f48894)), closes [#46](https://github.com/sentriz/wrtag/issues/46)
* **pathformat:** deprioritise legal names in artistsEn ([#292](https://github.com/sentriz/wrtag/issues/292)) ([382e341](https://github.com/sentriz/wrtag/commit/382e341652627a67e3abd2701a8f33e9dd76aa04))
* **wrtag:** count bytes instead of runes for filename trimming ([#258](https://github.com/sentriz/wrtag/issues/258)) ([01adb54](https://github.com/sentriz/wrtag/commit/01adb54243f45dd9f51855979f2d145b624e0b95))
* **wrtag:** keep the precision of partial dates ([4ab40ff](https://github.com/sentriz/wrtag/commit/4ab40ff47dd9a152132f98eb1ee441c7629c4477)), closes [#274](https://github.com/sentriz/wrtag/issues/274)
* **wrtag:** refuse a release whose tracks map to the same path ([#259](https://github.com/sentriz/wrtag/issues/259)) ([ea153dc](https://github.com/sentriz/wrtag/commit/ea153dc129a6cdb6fced197d9150a8b212fe2c8d))
* **wrtag:** stop dry runs reporting moved tracks and existing covers as extra files ([59add2c](https://github.com/sentriz/wrtag/commit/59add2c7fdd3fe683029d54b92b0510615434f41))
* **wrtagweb:** ask for basic auth on /op/ endpoints ([b1efcb4](https://github.com/sentriz/wrtag/commit/b1efcb499d5999fdcf27143a0842ee0cce021ef7)), closes [#291](https://github.com/sentriz/wrtag/issues/291)
* **wrtagweb:** update lint ([c397df3](https://github.com/sentriz/wrtag/commit/c397df32ed18542eecada39e361e802993da8da8))

## [0.34.0](https://github.com/sentriz/wrtag/compare/v0.33.0...v0.34.0) (2026-08-24)


### ⚠ BREAKING CHANGES

* **deps:** bump to go1.27

### Features

* **musicbrainz:** retry on 503, bump retry limit to 5 ([72aff32](https://github.com/sentriz/wrtag/commit/72aff32133ef8672a3ea4745a4a67d861b7b844e))
* **wrtag:** add cover-max-size config option ([#240](https://github.com/sentriz/wrtag/issues/240)) ([678ebea](https://github.com/sentriz/wrtag/commit/678ebea4744753822520fcfbc8701c6d440e4eb4))
* **wrtag:** add cover-source config option ([6916abe](https://github.com/sentriz/wrtag/commit/6916abea6f2bec4f0a4beec885dec5dbe12d542d)), closes [#239](https://github.com/sentriz/wrtag/issues/239)
* **wrtag:** respect umask for directories as well ([#237](https://github.com/sentriz/wrtag/issues/237)) ([f409ecc](https://github.com/sentriz/wrtag/commit/f409ecc5c2fa0e4bb53679c9cd0787aab7bda743))


### Bug Fixes

* **musicbrainz:** bump client timeout to 60s ([5ec727f](https://github.com/sentriz/wrtag/commit/5ec727ffb630eb3f47014930237d5929c910e1cd))


### Miscellaneous Chores

* **deps:** bump to go1.27 ([d5cada5](https://github.com/sentriz/wrtag/commit/d5cada571b4850452e3b3dc946e5bb39ec6f3709))

## [0.33.0](https://github.com/sentriz/wrtag/compare/v0.32.0...v0.33.0) (2026-07-07)


### Features

* **lyrics:** use browser UA when fetching ([#234](https://github.com/sentriz/wrtag/issues/234)) ([70eb74b](https://github.com/sentriz/wrtag/commit/70eb74befbfd4f2637d73965ae9190b1a45328bd))
* **metadata:** read bit depth, format, codec ([e47bada](https://github.com/sentriz/wrtag/commit/e47bada14e1e4d4268903d4a66d9ab0965ceda8e))
* **musicbrainz:** boost barcode, lower tracks in release search ([e5e8b45](https://github.com/sentriz/wrtag/commit/e5e8b454692708234cc9833a13199e43a6ffb4f3))


### Bug Fixes

* **docker:** don't recursive chown ([cc9b0d8](https://github.com/sentriz/wrtag/commit/cc9b0d8328e24b48e381729b374c7aa68e97f8e6)), closes [#218](https://github.com/sentriz/wrtag/issues/218)

## [0.32.0](https://github.com/sentriz/wrtag/compare/v0.31.0...v0.32.0) (2026-06-04)


### Features

* **ci:** update golangci-lint ([0281bd1](https://github.com/sentriz/wrtag/commit/0281bd19389b7373f3b897e33cedce8d77dab614))
* **lyrics:** bump lrclib rate limit ([1a1b895](https://github.com/sentriz/wrtag/commit/1a1b89507c835b37c71fdf4ae0194386da2fcdd4)), closes [#231](https://github.com/sentriz/wrtag/issues/231)
* **normtag:** add more alts ([945f036](https://github.com/sentriz/wrtag/commit/945f03696442bcb08153df735de5d00e2d61e725))
* **pathformat:** add releaseEn, releaseGroupEn, releaseOrGroupEn helpers ([1852151](https://github.com/sentriz/wrtag/commit/1852151e762d411d5e2a6a9fed7e27c2312312ad)), closes [#137](https://github.com/sentriz/wrtag/issues/137)
* **researchlink:** add mbid data ([cd55233](https://github.com/sentriz/wrtag/commit/cd552338232adc9175491a6b1508207c615ce78a))
* **wrtag:** add http retries ([1f00f00](https://github.com/sentriz/wrtag/commit/1f00f005cf10dad34bb1623c1176040d42b607c7)), closes [#231](https://github.com/sentriz/wrtag/issues/231)
* **wrtagweb:** update to htmx 4 ([bd33a7b](https://github.com/sentriz/wrtag/commit/bd33a7b88c5af1cbe6453353dd96cee0843dd532))
* **wrtag:** write LYRICIST, CONDUCTOR, PRODUCER, ARRANGER related fields ([10dd02a](https://github.com/sentriz/wrtag/commit/10dd02a41f94f0734d9836f3f3e1fec55f024953))
* **wrtag:** write MUSICBRAINZ_REMIXERID and MUSICBRAINZ_COMPOSERID ([dc8d525](https://github.com/sentriz/wrtag/commit/dc8d525ac50358ace9160d282bb00948cd585e38))


### Bug Fixes

* **docker:** run essentia-extractors stage on BUILDPLATFORM ([9f6f73b](https://github.com/sentriz/wrtag/commit/9f6f73b787919a64a722b9925f4dc6b88e4f5a87))
* **researchlink:** render MBID only on positive match ([a310a15](https://github.com/sentriz/wrtag/commit/a310a151145d7f741a59c9883b9fb3abfb537a90))

## [0.31.0](https://github.com/sentriz/wrtag/compare/v0.30.0...v0.31.0) (2026-05-15)


### Features

* **normtag:** add more artist credits ([fec4b6e](https://github.com/sentriz/wrtag/commit/fec4b6e433cb860ca27dd367d84278f90c7bda21))
* **wrtag:** trim very long filenames ([6b34ac7](https://github.com/sentriz/wrtag/commit/6b34ac7109150372997de535961f40260450e24b)), closes [#224](https://github.com/sentriz/wrtag/issues/224)


### Bug Fixes

* **coverparse:** filter more spectrograms ([4a6b4fd](https://github.com/sentriz/wrtag/commit/4a6b4fde187095d0de91adb0732cc05cd62b5e3b))
* **test:** skip case sensitivity check on darwin ([#219](https://github.com/sentriz/wrtag/issues/219)) ([1152eb6](https://github.com/sentriz/wrtag/commit/1152eb65fa9e6922037d3c7e853d6038b274d51b))

## [0.30.0](https://github.com/sentriz/wrtag/compare/v0.20.0...v0.30.0) (2026-04-07)


### ⚠ BREAKING CHANGES

* **wrtag:** revise path-format template data for media-aware tracks

### Features

* **pathformat:** add validations for multi disc releases ([9ea5bec](https://github.com/sentriz/wrtag/commit/9ea5bec4de9c13e5f9dabffecc26073d326f988f))
* **pathformat:** validate that there is always a safepath ([3eaa31b](https://github.com/sentriz/wrtag/commit/3eaa31b64e5df7a96b8f669c20b752c20759b440))
* separate rate limiting from timeouts ([b9e9a70](https://github.com/sentriz/wrtag/commit/b9e9a7055c81dfc642d49a71fb11889977406fb7))
* **wrtag:** add file-mode option to chmod files with respect to umask ([05f31c9](https://github.com/sentriz/wrtag/commit/05f31c94726d948586e668ff839729b5c0c2bde6)), closes [#204](https://github.com/sentriz/wrtag/issues/204)
* **wrtag:** filter out data tracks ([ce435d1](https://github.com/sentriz/wrtag/commit/ce435d12e3c57c37ee8a05412a255af242370179)), closes [#202](https://github.com/sentriz/wrtag/issues/202)
* **wrtagflag:** add hint for v0.30.0 migration ([ba07e0c](https://github.com/sentriz/wrtag/commit/ba07e0c51f6660cf7c48b3dda1310accd85070e6))
* **wrtag:** revise path-format template data for media-aware tracks ([c48707b](https://github.com/sentriz/wrtag/commit/c48707b6061df4473d2457c4d1f41d638ef4a132)), closes [#165](https://github.com/sentriz/wrtag/issues/165) [#177](https://github.com/sentriz/wrtag/issues/177) [#199](https://github.com/sentriz/wrtag/issues/199)
* **wrtag:** write disc information ([b9934f9](https://github.com/sentriz/wrtag/commit/b9934f96fd822f1900e56c22bddaced15c54aa87))
* **wrtag:** write track and disc total ([3d7fa95](https://github.com/sentriz/wrtag/commit/3d7fa9536d46e8b393c561f8e970fc9a21e3f3a4))


### Bug Fixes

* **docker:** tolerate existing user on container restart ([1e6eba7](https://github.com/sentriz/wrtag/commit/1e6eba7a37c054b798932d62cc29caa05118e2ed)), closes [#216](https://github.com/sentriz/wrtag/issues/216)
* **pathformat:** populate example IDs during validation ([fd6f2f4](https://github.com/sentriz/wrtag/commit/fd6f2f49a87644c1d8c33e7cc7f5585c8d434661)), closes [#215](https://github.com/sentriz/wrtag/issues/215)
* **wrtag:** resolve symlinks in dest paths to prevent trim deleting tracks ([7054606](https://github.com/sentriz/wrtag/commit/705460663db2292b6f53422f61178b1ffae4fd12)), closes [#214](https://github.com/sentriz/wrtag/issues/214)
* **wrtag:** run HTTP timeouts after rate limiter ([cebbf0a](https://github.com/sentriz/wrtag/commit/cebbf0aa526649b4bb55a9296a7c0ddd20d48640)), closes [#201](https://github.com/sentriz/wrtag/issues/201)
* **wrtagweb:** recover enqueued jobs on startup ([09b6f0e](https://github.com/sentriz/wrtag/commit/09b6f0e54f9288c851ad3ed2304fa1353e163212)), closes [#217](https://github.com/sentriz/wrtag/issues/217)

## [0.20.0](https://github.com/sentriz/wrtag/compare/v0.19.0...v0.20.0) (2026-01-12)


### Features

* **addon:** add `<cover>` marker for subproc ([7500d2f](https://github.com/sentriz/wrtag/commit/7500d2ff8edefb33283a46d1821a3bcb74ebc290)), closes [#190](https://github.com/sentriz/wrtag/issues/190)
* **addon:** add `<directory>` marker for subproc ([422f373](https://github.com/sentriz/wrtag/commit/422f37341b5fdc405c4950d670b3879fd0821d13)), closes [#185](https://github.com/sentriz/wrtag/issues/185)
* **ci:** bump golangci-lint ([522b1da](https://github.com/sentriz/wrtag/commit/522b1da46a47bfcff1ecb78739dc0b3e653b9b17))
* **ci:** test with race detector ([2ffca78](https://github.com/sentriz/wrtag/commit/2ffca78ab64e8c02b710c59300fafc6e29f4bcf3))
* **musicbrainz:** support country specific english locales ([6c1349d](https://github.com/sentriz/wrtag/commit/6c1349df406bb4816a292db00c13339305ad8bd2))
* **wrtag:** output covers with lowercase extension ([40c2029](https://github.com/sentriz/wrtag/commit/40c20297715d27b340b4bfa76be4575510f6d323)), closes [#198](https://github.com/sentriz/wrtag/issues/198)
* **wrtag:** set 30s timeout for searching releases ([59792fa](https://github.com/sentriz/wrtag/commit/59792fa457b21644509a3b2cc12164a76b072769))
* **wrtagweb:** add web-auth flag to control interface authentication ([a987111](https://github.com/sentriz/wrtag/commit/a98711115d671bfb090908558a9edca5bd3048e4)), closes [#172](https://github.com/sentriz/wrtag/issues/172) [#170](https://github.com/sentriz/wrtag/issues/170)
* **wrtagweb:** add web-num-workers option ([1fb6caf](https://github.com/sentriz/wrtag/commit/1fb6caf0320a707cd97e9cd1e4902489d92918c5))
* **wrtagweb:** log when cover download will be skipped ([9d94da1](https://github.com/sentriz/wrtag/commit/9d94da11f10044ea42d9ce9dfa661ad56381d085))
* **wrtagweb:** reduce database polling ([8f9f434](https://github.com/sentriz/wrtag/commit/8f9f4343dd2b933ee33e999fc6094ba4fdecf55a)), closes [#169](https://github.com/sentriz/wrtag/issues/169)
* **wrtagweb:** show `enqueued` jobs in a different colour ([6232aa5](https://github.com/sentriz/wrtag/commit/6232aa57d421a7badef2693bb90d619a7df5590f))
* **wrtagweb:** support optional parameter confirm in /op/{operation} ([#192](https://github.com/sentriz/wrtag/issues/192)) ([7db028e](https://github.com/sentriz/wrtag/commit/7db028eb05f4d96b28318808497e652938a9fa32))
* **wrtagweb:** support optional parameter mbid in /op/{operation} ([#191](https://github.com/sentriz/wrtag/issues/191)) ([2bb0b60](https://github.com/sentriz/wrtag/commit/2bb0b60fe9ecca72baf0791e06acdac213ef210b))
* **wrtag:** write multi valued RELEASETYPE, write COMPILATION only if VA ([c67655b](https://github.com/sentriz/wrtag/commit/c67655b0d4e42de7ba3210e25ecf624f4fc36051)), closes [#183](https://github.com/sentriz/wrtag/issues/183)


### Bug Fixes

* **essentia:** ignore warnings in stdout ([50a302b](https://github.com/sentriz/wrtag/commit/50a302b58ae8f63beb017f7e9ef93b7c454fa85a)), closes [#180](https://github.com/sentriz/wrtag/issues/180)
* **musicbrainz:** artistEnName should pick primary alias first, and not pick ended aliases ([#179](https://github.com/sentriz/wrtag/issues/179)) ([77e707b](https://github.com/sentriz/wrtag/commit/77e707b264592d9ad897f0e3dabf3556d54a38d7))
* **musicbrainz:** check non 2xx when downloading cover ([753a634](https://github.com/sentriz/wrtag/commit/753a634368ea0c44a10adb75d4c117765126cfe9))
* **musicbrainz:** filter Blu-ray media in FlatTracks ([#174](https://github.com/sentriz/wrtag/issues/174)) ([0b89f40](https://github.com/sentriz/wrtag/commit/0b89f403c0e46bcf7b11b6bfef8f202835692e6a))
* **test:** use portable realpath ([17c8b9a](https://github.com/sentriz/wrtag/commit/17c8b9a448cce59913e6bd2bcd2fe34addb0a1ee))
* **wrtag:** use original artist name in artistEnName if original uses latin script ([4c385b4](https://github.com/sentriz/wrtag/commit/4c385b4f8ef4058b56c9bc121634a481a359c525)), closes [#179](https://github.com/sentriz/wrtag/issues/179)
* **wrtagweb:** debounce SSE events ([69532c4](https://github.com/sentriz/wrtag/commit/69532c4e2b40643789859b3ca71aa6b87de91f60))
* **wrtagweb:** only try DestDir when job error is non fatal ([ae2741e](https://github.com/sentriz/wrtag/commit/ae2741ee1076d620a3ef6df84b755e336af818d7)), closes [#188](https://github.com/sentriz/wrtag/issues/188)

## [0.19.0](https://github.com/sentriz/wrtag/compare/v0.18.0...v0.19.0) (2025-10-09)


### Features

* **lyrics:** add LRCLib support ([2879598](https://github.com/sentriz/wrtag/commit/2879598cb73fc3f1d01ce6d4258dc8610add770e)), closes [#166](https://github.com/sentriz/wrtag/issues/166)
* **metadata:** add image properties, image-read, image-write, image-clear ([f50eb9f](https://github.com/sentriz/wrtag/commit/f50eb9fa5fe86137c649a9bfcac97d2ce19e77de))
* **normtag:** add more alternatives ([19bf034](https://github.com/sentriz/wrtag/commit/19bf03481e5e4c5322fd1ca508c9f4b23228d81a))
* **tags:** expose ReadImage ([d759d9b](https://github.com/sentriz/wrtag/commit/d759d9bc343f0ed6a29faee7144bb61940f45d10))


### Bug Fixes

* **lyrics:** add more query replacements ([33a2787](https://github.com/sentriz/wrtag/commit/33a27876ae95b57f48244f1e4bedd62caffa7a92))
* **lyrics:** handle track not found vs track has no lyrics ([08db046](https://github.com/sentriz/wrtag/commit/08db046f652919f3b3b443aa5e8ea236c43118d5))
* **metadata:** make image-clear clear all images not first index ([5fee9b1](https://github.com/sentriz/wrtag/commit/5fee9b15100a22c474c038f7e37c35e9c0b110fc))

## [0.18.0](https://github.com/sentriz/wrtag/compare/v0.17.1...v0.18.0) (2025-09-14)


### Features

* **docker:** include essentia extractor binary in container image ([#162](https://github.com/sentriz/wrtag/issues/162)) ([4aa435e](https://github.com/sentriz/wrtag/commit/4aa435e8b332507a8e17f4a4caf6208cd9e24fe5))
* **musicbrainz:** boost track num and label info search terms when searching ([18e27e3](https://github.com/sentriz/wrtag/commit/18e27e3a6dca25729a08fd46dd8f7d34e3ed8a05))
* **notifications:** add `suppress-after-action` notification-uri config option ([31beddc](https://github.com/sentriz/wrtag/commit/31beddccee021c883a3285765bae24d4512a26c6))
* **pathformat:** add `safepathUnicode` function ([#160](https://github.com/sentriz/wrtag/issues/160)) ([f2bd09c](https://github.com/sentriz/wrtag/commit/f2bd09c260c1aede172944c2e1f717e03506bddf))
* **wrtagweb:** record job update time ([57b6276](https://github.com/sentriz/wrtag/commit/57b62769b52b2f5eacf680bac7729b092643d9b9))


### Bug Fixes

* **docker:** fix `chown` calls in `docker-entry` ([#163](https://github.com/sentriz/wrtag/issues/163)) ([535a93e](https://github.com/sentriz/wrtag/commit/535a93e34984c9d44218d52600dc014f107771b4))

## [0.17.1](https://github.com/sentriz/wrtag/compare/v0.17.0...v0.17.1) (2025-09-01)


### Bug Fixes

* **coverparse:** handle out of range integers ([d3da33c](https://github.com/sentriz/wrtag/commit/d3da33c5321cd2b2d17baa9ce568e0f8ef3412bb))

## [0.17.0](https://github.com/sentriz/wrtag/compare/v0.16.0...v0.17.0) (2025-08-22)


### Features

* **wrtag:** log all started subprocesses ([c9d5065](https://github.com/sentriz/wrtag/commit/c9d5065e6b58a2f49dc2fcee62294ba592b634c0))


### Bug Fixes

* **lyrics:** don't try recurse a null node ([6f7a173](https://github.com/sentriz/wrtag/commit/6f7a173f67a870a041e0cf38e552704bd902afb6)), closes [#153](https://github.com/sentriz/wrtag/issues/153)
* **wrtag:** render space in diff table ([3db7fce](https://github.com/sentriz/wrtag/commit/3db7fceaf10b741e4b1a8e15066707a96805a33c))

## [0.16.0](https://github.com/sentriz/wrtag/compare/v0.15.0...v0.16.0) (2025-08-20)


### Features

* **config:** add more research-link examples ([94ae218](https://github.com/sentriz/wrtag/commit/94ae2185b0bd35418bdd402bf6f97cbb224b0732))
* **contrib:** add shell completions for fish and bash ([#145](https://github.com/sentriz/wrtag/issues/145)) ([258e17e](https://github.com/sentriz/wrtag/commit/258e17ed1685a74d11ac74f952f094ef72506ecf)), closes [#140](https://github.com/sentriz/wrtag/issues/140)
* **docker:** support PGID/PUID env vars ([4099679](https://github.com/sentriz/wrtag/commit/4099679a4bcbf74eb6dfab5666f56464e308fe96)), closes [#147](https://github.com/sentriz/wrtag/issues/147)
* **wrtag:** support symlinks in operations and path-format root ([1c9b33b](https://github.com/sentriz/wrtag/commit/1c9b33b86f32e95205caf53bb3a78e48ce0d8ca6)), closes [#149](https://github.com/sentriz/wrtag/issues/149) [#141](https://github.com/sentriz/wrtag/issues/141)
* **wrtagweb:** autocomplete manual import dirs ([9783d7a](https://github.com/sentriz/wrtag/commit/9783d7a57a79fbf2d411dc22b269568df513e994)), closes [#151](https://github.com/sentriz/wrtag/issues/151)


### Bug Fixes

* **coverparse:** correctly prioritize filenames with keywords ([#143](https://github.com/sentriz/wrtag/issues/143)) ([01f0e83](https://github.com/sentriz/wrtag/commit/01f0e839f9a2bedb661a78026a295fdd49aa81a3))
* **wrtagweb:** wrap multiple research-links ([b98a1e2](https://github.com/sentriz/wrtag/commit/b98a1e29e0a67733ed06c82a48bbbe46f51f575c))

## [0.15.0](https://www.github.com/sentriz/wrtag/compare/v0.14.0...v0.15.0) (2025-07-17)


### Features

* **metadata:** print keys in order they came ([7abac5d](https://www.github.com/sentriz/wrtag/commit/7abac5d507a135ef1e69fbc92e22ffebaeef68a7))
* **musicdesc:** new addon for key and bpm detection ([53b79bd](https://www.github.com/sentriz/wrtag/commit/53b79bdb08dd4addb09aad740bfebe925cca16f2)), closes [#110](https://www.github.com/sentriz/wrtag/issues/110) [#109](https://www.github.com/sentriz/wrtag/issues/109)
* **wrtagweb:** add pprof handlers ([82f87b3](https://www.github.com/sentriz/wrtag/commit/82f87b3836fdd2e0d4da418d366e21ac08aa13c9))
* **wrtag:** write `COMPOSER` tag ([1dad865](https://www.github.com/sentriz/wrtag/commit/1dad865699a635c402c39e21c8aa9d865ae25627))
* **wrtag:** write `ISRC` tag ([5004569](https://www.github.com/sentriz/wrtag/commit/5004569b191e965b19c1abf31ddcf103b2614e37))


### Bug Fixes

* **wrtag:** handle case where src dirs have string prefix of path-format root ([2162391](https://www.github.com/sentriz/wrtag/commit/2162391cec28e43a5089dc86d5b4695e3e5d0ae3)), closes [#135](https://www.github.com/sentriz/wrtag/issues/135)

## [0.14.0](https://www.github.com/sentriz/wrtag/compare/v0.13.0...v0.14.0) (2025-06-28)


### ⚠ BREAKING CHANGES

* **wrtag:** rename `tag-weight` option to `diff-weight`
* **wrtag:** tag mainly as `BARCODE` instead of `UPC`, use `Barcode` in research-links
* **wrtag:** clear unknown tags by default

### Features

* **config:** add discogs research-link example ([f3ddfef](https://www.github.com/sentriz/wrtag/commit/f3ddfefd3478155499da2b2394905361f2a02503))
* **pathformat:** add `artistsSort` and `artistsSortString` helpers ([6f63702](https://www.github.com/sentriz/wrtag/commit/6f63702fefe02b79e017b9eaadc8053d985b744a))
* **pathformat:** add `the` helper ([b53bccc](https://www.github.com/sentriz/wrtag/commit/b53bccc10027bfb9f54282540e40bc1f3eef76c3)), closes [#123](https://www.github.com/sentriz/wrtag/issues/123)
* **pathformat:** set index to 0 for pregap tracks ([4f9c2c2](https://www.github.com/sentriz/wrtag/commit/4f9c2c2369ea450cf50819ac87cf6c1e5c130cfa)), closes [#124](https://www.github.com/sentriz/wrtag/issues/124)
* **tagmap:** also keep ReplayGain range settings, and INITIALKEY ([7afda34](https://www.github.com/sentriz/wrtag/commit/7afda3446e4527539e834918a86c37a3338280a6))
* **tagmap:** write "MUSICBRAINZ_RELEASETRACKID" tag ([4f13881](https://www.github.com/sentriz/wrtag/commit/4f13881adb7779eb08a5778f13f5cb6c69ade7b5))
* **tagmap:** write "RELEASETYPE" tag ([c19bd5d](https://www.github.com/sentriz/wrtag/commit/c19bd5d270d7ef24dd067af2a2b60dd01d93f0d4))
* **tags:** add more known tags and variants ([9fb9f2a](https://www.github.com/sentriz/wrtag/commit/9fb9f2ae2795791dc6fbfe91cdd41f6dcdeb5299))
* **wrtag:** add `tag-config` option ([97acec5](https://www.github.com/sentriz/wrtag/commit/97acec5819607cb19b19f168ebadcb636f2abdff)), closes [#120](https://www.github.com/sentriz/wrtag/issues/120) [#107](https://www.github.com/sentriz/wrtag/issues/107)
* **wrtag:** add some more tests ([b96b53f](https://www.github.com/sentriz/wrtag/commit/b96b53fe021695158e462ad4ac6a0234532d877a))
* **wrtag:** clear unknown tags by default ([0c94f10](https://www.github.com/sentriz/wrtag/commit/0c94f100bf75e9e22a4a5219198af5482c67c2df)), closes [#115](https://www.github.com/sentriz/wrtag/issues/115)
* **wrtag:** rename `tag-weight` option to `diff-weight` ([a25e256](https://www.github.com/sentriz/wrtag/commit/a25e256a061fe3bb2bb864cef59e89fd6a44ef3f))
* **wrtag:** tag mainly as `BARCODE` instead of `UPC`, use `Barcode` in research-links ([e263dd6](https://www.github.com/sentriz/wrtag/commit/e263dd633970a6eebb31a23cc88de8bfea179aad)), closes [#121](https://www.github.com/sentriz/wrtag/issues/121)
* **wrtag:** write REMIXER/REMIXERS tags ([238ef45](https://www.github.com/sentriz/wrtag/commit/238ef451e9a5ad6a5d3f2a68b2ed820def55b592)), closes [#77](https://www.github.com/sentriz/wrtag/issues/77)


### Bug Fixes

* **wrtag:** remove `TRACKC` tag alternative ([d1d41c5](https://www.github.com/sentriz/wrtag/commit/d1d41c5e9b9f8bb28811fdbcf43034b1b99c9491))

## [0.13.0](https://www.github.com/sentriz/wrtag/compare/v0.12.0...v0.13.0) (2025-05-30)


### Features

* **ci:** use native gha cache ([9795428](https://www.github.com/sentriz/wrtag/commit/97954283ba4e4bd195e3364e972cf44e98520c87))
* **lyrics:** esc `&` in for Genius ([2bd0b3e](https://www.github.com/sentriz/wrtag/commit/2bd0b3e698bbf0f19c607a5d804ad15679260036))

## [0.12.0](https://www.github.com/sentriz/wrtag/compare/v0.11.0...v0.12.0) (2025-05-29)


### Features

* **ci:** add errcheck ([6ff44e1](https://www.github.com/sentriz/wrtag/commit/6ff44e1d17c119152b2b4730aeb3d46e7905cc12))
* **ci:** add more linters ([69f2c82](https://www.github.com/sentriz/wrtag/commit/69f2c8200217c88e98a27f414b720abbf325fb88))
* **ci:** cache docker builds ([8f2a5c4](https://www.github.com/sentriz/wrtag/commit/8f2a5c4c1b326207aeb283402b138beaa658340a))
* **metadata:** buffer stdout for `read` ([8911983](https://www.github.com/sentriz/wrtag/commit/89119832a6a9d21137f7ea666b471295566433ee))
* **wrtag:** adjust tag match to account for larger left side ([0de5233](https://www.github.com/sentriz/wrtag/commit/0de52339085dd012551be8e9a3676e4542a089f9))
* **wrtagweb:** restart old in-progress jobs on startup ([173fad9](https://www.github.com/sentriz/wrtag/commit/173fad9bebaac432dd9ee588a38ff45004cbe00b))
* **wrtagweb:** set manual import form width to 500px by default ([#102](https://www.github.com/sentriz/wrtag/issues/102)) ([d2ae6a1](https://www.github.com/sentriz/wrtag/commit/d2ae6a1daa9c54c81e9f2a99fec8f02404649480))


### Bug Fixes

* **lyrics:** pass rate limit lyric sources ([a29d477](https://www.github.com/sentriz/wrtag/commit/a29d4776a573ecf31b729a625b5d17cc94a9c6c7))
* **wrtagweb:** horizonal overflow on mobile ([0dc263b](https://www.github.com/sentriz/wrtag/commit/0dc263b959a32c7305201f8dffc9bcf9a1aba6e2)), closes [#106](https://www.github.com/sentriz/wrtag/issues/106)
* **wrtagweb:** return error in template execute ([07d1b31](https://www.github.com/sentriz/wrtag/commit/07d1b31e5bd117e1a50e332e374d47b91c3ef469))

## [0.11.0](https://www.github.com/sentriz/wrtag/compare/v0.9.0...v0.11.0) (2025-04-17)


### ⚠ BREAKING CHANGES

* **ci:** upgrade to go1.24, bump golangci-lint

### Features

* **ci:** upgrade to go1.24, bump golangci-lint ([1c8c8e0](https://www.github.com/sentriz/wrtag/commit/1c8c8e0fa55aed786b23d34dcf1b4f498e0dff95))
* **wrtag:** add a `reflink` operation ([343f601](https://www.github.com/sentriz/wrtag/commit/343f6019f579b47be7575ff18bf120b3a0b1eb04)), closes [#87](https://www.github.com/sentriz/wrtag/issues/87)
* **wrtag:** support atomic copies ([77767dc](https://www.github.com/sentriz/wrtag/commit/77767dc741d79302254af871895ba46b5f1a2d7a))
* **wrtagweb:** process user actions in job loop ([9ec8b67](https://www.github.com/sentriz/wrtag/commit/9ec8b67198af43fd89d015cfd9470b6d80df9501))


### Bug Fixes

* **wrtag:** clamp score to 0-100 ([3f587d4](https://www.github.com/sentriz/wrtag/commit/3f587d44f87f879a4c44e9de58229958078037df))

## [0.9.0](https://www.github.com/sentriz/wrtag/compare/v0.8.1...v0.9.0) (2025-03-23)


### Features

* **wrtag:** support using english locale paths in path-format ([62b776e](https://www.github.com/sentriz/wrtag/commit/62b776e5ff42c5f963fc53ae2a08f6938f024277)), closes [#85](https://www.github.com/sentriz/wrtag/issues/85)

### [0.8.1](https://www.github.com/sentriz/wrtag/compare/v0.8.0...v0.8.1) (2025-03-16)


### Bug Fixes

* **lyrics:** write to file not lyrics string ([47d83a4](https://www.github.com/sentriz/wrtag/commit/47d83a42b7b74d96b9c22b2c078d90766df19957)), closes [#81](https://www.github.com/sentriz/wrtag/issues/81)

## [0.8.0](https://www.github.com/sentriz/wrtag/compare/v0.7.0...v0.8.0) (2025-03-14)


### ⚠ BREAKING CHANGES

* **pathformat:** tidy up keys

### Features

* **musicbrainz:** compilation if VA or compilation secondary types ([c38bc59](https://www.github.com/sentriz/wrtag/commit/c38bc5906b15ed191f99895c2a7d6e403b980e63))


### Code Refactoring

* **pathformat:** tidy up keys ([58ea3a8](https://www.github.com/sentriz/wrtag/commit/58ea3a810fd98856c68d53d591a9970c561c6fbd)), closes [#80](https://www.github.com/sentriz/wrtag/issues/80)

## [0.7.0](https://www.github.com/sentriz/wrtag/compare/v0.6.1...v0.7.0) (2025-01-04)


### Features

* **wrtag:** avoid more IO when no tag changes ([b4da400](https://www.github.com/sentriz/wrtag/commit/b4da4000fa4c597cf4fd1bd5c9771260bcb953ca))


### Bug Fixes

* **tagmap:** normalise empty vs null tags ([676d640](https://www.github.com/sentriz/wrtag/commit/676d6404176cb4708a8c85d9a912005fb18550c1))
* **wrtag:** don't wipe unknown metadata ([1a9f99e](https://www.github.com/sentriz/wrtag/commit/1a9f99ea3a0c267323bcd7ef3b90b9a3d5950779))

### [0.6.1](https://www.github.com/sentriz/wrtag/compare/v0.6.0...v0.6.1) (2024-12-11)


### Bug Fixes

* **wrtag:** fix windows tag read/write ([e5c9013](https://www.github.com/sentriz/wrtag/commit/e5c901365d3c2539b948193868788ea74152c2ae))

## [0.6.0](https://www.github.com/sentriz/wrtag/compare/v0.5.1...v0.6.0) (2024-12-06)


### Features

* rebrand back to wrtag ([2a9c836](https://www.github.com/sentriz/wrtag/commit/2a9c836120a3ef360ec7c7ed2c138d7f5f6f8e8b))

### [0.5.1](https://www.github.com/sentriz/wrtag/compare/v0.5.0...v0.5.1) (2024-12-05)


### Bug Fixes

* **ci:** upload binaries ([9d8d9b3](https://www.github.com/sentriz/wrtag/commit/9d8d9b324d967890f1823463849169ef66fe21c4))

## [0.5.0](https://www.github.com/sentriz/wrtag/compare/v0.4.0...v0.5.0) (2024-12-05)


### Features

* **ci:** use matrix to build binaries ([938ae37](https://www.github.com/sentriz/wrtag/commit/938ae379056646a4f3801405d136b7d8273e34f1))

## [0.4.0](https://www.github.com/sentriz/wrtag/compare/v0.3.0...v0.4.0) (2024-12-05)


### Features

* **ci:** don't use qemu for multi platform builds ([b4b90c0](https://www.github.com/sentriz/wrtag/commit/b4b90c08eeedcd500c7a0961759d4b9798cb1e81))

## [0.3.0](https://www.github.com/sentriz/wrtag/compare/v0.2.2...v0.3.0) (2024-12-01)


### ⚠ BREAKING CHANGES

* rebrand to wrtag
* rename `wrtagsync` -> `wrtag sync`

### Features

* rebrand to wrtag ([a8399af](https://www.github.com/sentriz/wrtag/commit/a8399af5452f037689d1f66ad57907541c1d9a93)), closes [#58](https://www.github.com/sentriz/wrtag/issues/58)
* rename `wrtagsync` -> `wrtag sync` ([a3c097f](https://www.github.com/sentriz/wrtag/commit/a3c097f1197d4e63780c0b66be08a8c3ff7c379c))

### [0.2.2](https://www.github.com/sentriz/wrtag/compare/v0.2.1...v0.2.2) (2024-11-28)


### Bug Fixes

* **ci:** upload binaries to output tag ([c0b5677](https://www.github.com/sentriz/wrtag/commit/c0b5677b9b077cc2c710d5712f2b3531a377bf4f))

### [0.2.1](https://www.github.com/sentriz/wrtag/compare/v0.2.0...v0.2.1) (2024-11-28)


### Bug Fixes

* **ci:** don't use hardcoded binary names ([c9a80b2](https://www.github.com/sentriz/wrtag/commit/c9a80b2be3d4f2ee38e932169ab2701fd6983584))

## [0.2.0](https://www.github.com/sentriz/wrtag/compare/v0.1.0...v0.2.0) (2024-11-28)


### Features

* **ci:** faster binary build ([696eb83](https://www.github.com/sentriz/wrtag/commit/696eb838bdd2a5608359a475faa80f3c28c740e8))

## 0.1.0 (2024-11-28)


### ⚠ BREAKING CHANGES

* **wrtagweb:** replace bolt with sqlite

### Features

* **ci:** add binaries ([dcf0424](https://www.github.com/sentriz/wrtag/commit/dcf042458978ec0743e79b8b43abb0759e61ab49))
* **clientutil:** log with ctx ([814372a](https://www.github.com/sentriz/wrtag/commit/814372ac47c3e8847634d21e3bdaab753499cf96))
* use go.senan.xyz/taglib-wasm ([5318e65](https://www.github.com/sentriz/wrtag/commit/5318e65c4a1ebb386e442c2056eae9304b5ffaab))
* **wrtag:** validate situations where tracks can't be sorted before matching ([20c616a](https://www.github.com/sentriz/wrtag/commit/20c616a13e5f112a88e42c724f545534a2279393)), closes [#52](https://www.github.com/sentriz/wrtag/issues/52)
* **wrtagweb:** enforce db path ([a6bf28f](https://www.github.com/sentriz/wrtag/commit/a6bf28f8ae4a8917abc24ee34d966b519d1a8358))
* **wrtagweb:** replace bolt with sqlite ([26e6889](https://www.github.com/sentriz/wrtag/commit/26e688999e252ca5c15eb4c14433319e4b0ae195))


### Bug Fixes

* **metadata:** adjust help output ([76568c5](https://www.github.com/sentriz/wrtag/commit/76568c5ed8382647a3ede5ce9421c85b8cd4a33c))
* **tag:** bump go-taglib-wasm ([cdfb74c](https://www.github.com/sentriz/wrtag/commit/cdfb74ca3453139ec471c236b244c56c353a57ab))
