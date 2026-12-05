# Changelog

## [0.3.0](https://github.com/JoshJancula/jevkit/compare/v0.2.1...v0.3.0) (2026-12-05)


### Added

* **redact:** route every Jev send through one audited gate ([f0ae6d2](https://github.com/JoshJancula/jevkit/commit/f0ae6d289abd48c4a5a5acdb86d284133f944c3d))
* **redact:** route every Jev send through one audited gate ([1e9e62d](https://github.com/JoshJancula/jevkit/commit/1e9e62d72101653d0dd2f2d5ec3cd903dda12434))


### Fixed

* correct sdlc, compaction and installer bugs found in audit ([511f66d](https://github.com/JoshJancula/jevkit/commit/511f66dee951c7469f4f6ff3d324142801945d62))
* preserve the default Jev breaker and cover config cache rewrites ([965dce1](https://github.com/JoshJancula/jevkit/commit/965dce10ca004cc05e614f61e7ac0a0022536c5b))
* propagate worktree identity setup failures ([1d9dee0](https://github.com/JoshJancula/jevkit/commit/1d9dee0eb86744884412b1f514ee156c28d17d57))
* **redact:** enforce source exclusions at the shared send gate ([0d43d1d](https://github.com/JoshJancula/jevkit/commit/0d43d1d8b840fbe0af311fe53e82d0120b3330bc))
* **redact:** enforce source exclusions at the shared send gate ([1bfd0a0](https://github.com/JoshJancula/jevkit/commit/1bfd0a099e5d6563b1f499f9f6ba323c15287364))
* **sdlc:** make log rollover and review tests Windows-safe ([e74225b](https://github.com/JoshJancula/jevkit/commit/e74225b61a13968edcb9894b6e62b4a7e3046147))


### Performance

* cache dashboard logs and avoid repeated inventory and Git work ([e0d2a42](https://github.com/JoshJancula/jevkit/commit/e0d2a4208d9a3ae485019f3665a0cc988f7556e7))
* cache registry criteria and defer injection allowlist reads ([036908c](https://github.com/JoshJancula/jevkit/commit/036908c1c0a689c0b045d59e47b73becea1704d4))
* cache validated enrollment files while detecting edited settings ([69cfafa](https://github.com/JoshJancula/jevkit/commit/69cfafa0ed4495ce592447bdc91446d7c154aa84))
* reuse decoded runtime events for replies and measured usage ([2717b10](https://github.com/JoshJancula/jevkit/commit/2717b10e635b27c907393c7eeeb2ebc41a0d158c))
* stop recompiling regexes and reclassifying lines on hot paths ([b813742](https://github.com/JoshJancula/jevkit/commit/b8137425ab8e26fc3b0a7e9d1216457150dd0357))

## [0.2.1](https://github.com/JoshJancula/jevkit/compare/v0.2.0...v0.2.1) (2026-10-06)


### Fixed

* **install:** accept release signatures made from main ([af1cecf](https://github.com/JoshJancula/jevkit/commit/af1cecf6639250ccb2b843df76a3b4082785005d))
* **install:** accept release signatures made from main ([68a653e](https://github.com/JoshJancula/jevkit/commit/68a653e0a83f555c5c526fe85ec8b87dbf47e9d4))

## [0.2.0](https://github.com/JoshJancula/jevkit/compare/v0.1.0...v0.2.0) (2026-10-06)


### Added

* **cli:** support jevkit --version ([73f6b1b](https://github.com/JoshJancula/jevkit/commit/73f6b1bff38a82310b6ffdf4716c8f508607523e))


### Fixed

* **install:** keep the archive path when verifying its checksum ([c4fac09](https://github.com/JoshJancula/jevkit/commit/c4fac0911e765115b4277e8cbdd9991332ef18b5))

## 0.1.0 (2026-09-30)

### Added

* add adaptive SDLC and improve CLI output ([33b1587](https://github.com/JoshJancula/jevkit/commit/33b1587168dcb117c6f927542b16cc6092e6b7ab))
* add manual Jev ask command ([44e080b](https://github.com/JoshJancula/jevkit/commit/44e080b29405e13d9b20c0a95268ecbfb4dd2586))
* compact supported agent hook output ([01c8779](https://github.com/JoshJancula/jevkit/commit/01c8779039b93a9ee89d7e02c12fff1f2d6949ec))
* expand Jevkit agent integrations and CLI ([7c0d79f](https://github.com/JoshJancula/jevkit/commit/7c0d79fbc1cbebf62d63ddfc0858597211947c57))
* harden runtime integrations and policies ([6134982](https://github.com/JoshJancula/jevkit/commit/613498239e01f707eb6914661905c511bdd127d5))
* prompt injection detection ([ced3a6a](https://github.com/JoshJancula/jevkit/commit/ced3a6a3a3d5bdb67376f5af36f9aeaf58901e61))
* **release:** prepare GitHub binaries and streamline docs ([4a786f6](https://github.com/JoshJancula/jevkit/commit/4a786f6fbb5678f6816b82fa70392525664d164d))
* **sdlc:** add run budgets, keep-awake, and Release Please versioning ([36eb578](https://github.com/JoshJancula/jevkit/commit/36eb5787ab9d3e7d0bb0d0373d971c68b48c5da6))
* **sdlc:** configure agent tools and runtime arguments ([f886d69](https://github.com/JoshJancula/jevkit/commit/f886d690353e731729f14086fddd5667430f7f96))
* **sdlc:** prefill roster tool settings and examples ([75470d1](https://github.com/JoshJancula/jevkit/commit/75470d1d1cacdd2428a59adf09572b5698cf48a1))
* **usage:** track agent time and show usage by model, role, and SDLC run ([f129c7b](https://github.com/JoshJancula/jevkit/commit/f129c7b60aeae06b8d080535fe66597bd6775843))

### Fixed

* handle Windows URLs and mixed path separators ([36d299c](https://github.com/JoshJancula/jevkit/commit/36d299c90819644ef5bc46d1a7babc0af48f3b65))
* make CI green on Windows and bump golangci-lint for Go 1.26 ([7514464](https://github.com/JoshJancula/jevkit/commit/75144643699395ec185ae43d6e323aaa68a98d22))
* pass PR lint and Windows checks ([d787a76](https://github.com/JoshJancula/jevkit/commit/d787a7602a726dbdb771ff38012d053e0f46d2b5))
* resolve CI lint and Windows breaker race ([a0d9125](https://github.com/JoshJancula/jevkit/commit/a0d9125b3cd1ff0e11ecca4290f60c8b725e0401))
* **ci:** unblock first release checks ([9ddc576](https://github.com/JoshJancula/jevkit/commit/9ddc576cddf4a0c229ffe6f7c6571547fe7cd5f2))
