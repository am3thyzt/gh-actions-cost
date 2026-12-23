# Changelog

## [0.2.0](https://github.com/am3thyzt/gh-actions-cost/compare/v0.1.0...v0.2.0) (2026-12-23)


### Features

* **web:** show top repositories in runner minute tooltips ([#75](https://github.com/am3thyzt/gh-actions-cost/issues/75)) ([e140b98](https://github.com/am3thyzt/gh-actions-cost/commit/e140b980d90dc823fd9cd3ebeb856b434983cd9a))


### Bug Fixes

* **web:** explain reported usage and simplify the chart legend ([#74](https://github.com/am3thyzt/gh-actions-cost/issues/74)) ([dde8f94](https://github.com/am3thyzt/gh-actions-cost/commit/dde8f94cc58f837ec52230b77569baacd962bdf3))

## 0.1.0 (2026-12-22)


### Features

* **cli:** add config commands and document the working CLI ([#28](https://github.com/am3thyzt/gh-actions-cost/issues/28)) ([d5d191f](https://github.com/am3thyzt/gh-actions-cost/commit/d5d191f44cf7f1685f20549ebd25bb469e74decf))
* **cli:** add the Cobra command with validated flags and exports ([#27](https://github.com/am3thyzt/gh-actions-cost/issues/27)) ([dce1860](https://github.com/am3thyzt/gh-actions-cost/commit/dce1860f770aa094ff86662ec889e6fd4d782970))
* **cli:** print bundled third-party licenses ([#72](https://github.com/am3thyzt/gh-actions-cost/issues/72)) ([c8e4fa4](https://github.com/am3thyzt/gh-actions-cost/commit/c8e4fa41ed5e47d81794b2207c20cf67bbe8eb57))
* **cli:** start the dashboard with --web and the TUI's o key ([#37](https://github.com/am3thyzt/gh-actions-cost/issues/37)) ([67e2a91](https://github.com/am3thyzt/gh-actions-cost/commit/67e2a91e81b3bd2dcb5550072188a075d9060daf))
* **cli:** start the terminal UI by default ([#33](https://github.com/am3thyzt/gh-actions-cost/issues/33)) ([7ee8d24](https://github.com/am3thyzt/gh-actions-cost/commit/7ee8d24a602c6304b7181b68034ef16ff955d7ff))
* **config:** add dashboard port and no-open settings ([#34](https://github.com/am3thyzt/gh-actions-cost/issues/34)) ([1a24096](https://github.com/am3thyzt/gh-actions-cost/commit/1a240966aa69e5ec2cc8290677eefed459e89505))
* **config:** add versioned local settings store ([#23](https://github.com/am3thyzt/gh-actions-cost/issues/23)) ([f96eb42](https://github.com/am3thyzt/gh-actions-cost/commit/f96eb4258251d5bbd9662a597658f967a4239233))
* gh extension の scaffold と CI を追加 ([#1](https://github.com/am3thyzt/gh-actions-cost/issues/1)) ([298be5b](https://github.com/am3thyzt/gh-actions-cost/commit/298be5bbe256cd18d26d54ec1555ff5a4e78e068))
* **github:** fetch and cache monthly usage snapshots ([#25](https://github.com/am3thyzt/gh-actions-cost/issues/25)) ([7425ba0](https://github.com/am3thyzt/gh-actions-cost/commit/7425ba080e4baf860d95617a63e35cb0edf98f6d))
* **github:** resolve the GitHub CLI account and explain access errors ([#24](https://github.com/am3thyzt/gh-actions-cost/issues/24)) ([59d2a35](https://github.com/am3thyzt/gh-actions-cost/commit/59d2a3513b5933036410c205fb6214913d7a707e))
* **i18n:** add shared English and Japanese catalogs ([#30](https://github.com/am3thyzt/gh-actions-cost/issues/30)) ([3a94784](https://github.com/am3thyzt/gh-actions-cost/commit/3a9478469e1d30f520feda7ed817af9c07b8e4db))
* **output:** export monthly reports as JSON and CSV ([#26](https://github.com/am3thyzt/gh-actions-cost/issues/26)) ([c7b0aae](https://github.com/am3thyzt/gh-actions-cost/commit/c7b0aaed0696e02f5752884f30a682536333ad47))
* **tui:** adapt chart and list layouts to terminal width and height ([#51](https://github.com/am3thyzt/gh-actions-cost/issues/51)) ([419808a](https://github.com/am3thyzt/gh-actions-cost/commit/419808a64aa98b53b5a474db66a6b5f2dedd4fa7))
* **tui:** add terminal text helpers and Unicode charts ([#31](https://github.com/am3thyzt/gh-actions-cost/issues/31)) ([2440810](https://github.com/am3thyzt/gh-actions-cost/commit/24408100d642754a7bd34254df148f29d6dac7a8))
* **tui:** add the Bubble Tea terminal UI ([#32](https://github.com/am3thyzt/gh-actions-cost/issues/32)) ([f4c818c](https://github.com/am3thyzt/gh-actions-cost/commit/f4c818ceb6cf4f145a9c8d48a10a9a5329ed0ce2))
* **tui:** add weekday and month-to-date columns to Daily ([#60](https://github.com/am3thyzt/gh-actions-cost/issues/60)) ([352ed14](https://github.com/am3thyzt/gh-actions-cost/commit/352ed14bcb50b28f0b5dd61a829a621553b3f1f3))
* **tui:** compare a day with the month to date and break it down by SKU ([#61](https://github.com/am3thyzt/gh-actions-cost/issues/61)) ([083890e](https://github.com/am3thyzt/gh-actions-cost/commit/083890e9b20f820b7c32e7c98b32ba21ced62cbb))
* **tui:** compare gross and net cost in Costs ([#63](https://github.com/am3thyzt/gh-actions-cost/issues/63)) ([b793d25](https://github.com/am3thyzt/gh-actions-cost/commit/b793d258110cfec54d7fd2bb3f6a0f01582239c4))
* **tui:** explore selected days directly from Overview ([#59](https://github.com/am3thyzt/gh-actions-cost/issues/59)) ([06d12b5](https://github.com/am3thyzt/gh-actions-cost/commit/06d12b5e7a86a6d3fa0c1f72d0e4634265556403))
* **tui:** fit Costs and help to short and narrow terminals ([#52](https://github.com/am3thyzt/gh-actions-cost/issues/52)) ([70d8541](https://github.com/am3thyzt/gh-actions-cost/commit/70d8541acfd808db4324a5684a9e9c16227ab031))
* **tui:** focus interactive panels and scroll within the focused panel ([#57](https://github.com/am3thyzt/gh-actions-cost/issues/57)) ([d81a7ba](https://github.com/am3thyzt/gh-actions-cost/commit/d81a7ba83bc1709ee6c59c88c172200dbd0c98f4))
* **tui:** scale charts with value and date axes ([#58](https://github.com/am3thyzt/gh-actions-cost/issues/58)) ([fbe165b](https://github.com/am3thyzt/gh-actions-cost/commit/fbe165b8e09f3cff239ba1eb775dad486e82ddab))
* **tui:** show each Costs row's repositories ([#64](https://github.com/am3thyzt/gh-actions-cost/issues/64)) ([448138d](https://github.com/am3thyzt/gh-actions-cost/commit/448138d20d4c9ebb1471e5a22ba410096e898e5c))
* **tui:** show the active sort order and standardize usage labels ([#62](https://github.com/am3thyzt/gh-actions-cost/issues/62)) ([0df20cc](https://github.com/am3thyzt/gh-actions-cost/commit/0df20ccb08e4df4355ae53b98831f5fe9fc54c89))
* **usage:** add exact decimals and UTC periods ([#19](https://github.com/am3thyzt/gh-actions-cost/issues/19)) ([072f616](https://github.com/am3thyzt/gh-actions-cost/commit/072f61637664228f47540e8aeeba101f4533de96))
* **usage:** aggregate monthly Actions usage ([#20](https://github.com/am3thyzt/gh-actions-cost/issues/20)) ([ed8a8a0](https://github.com/am3thyzt/gh-actions-cost/commit/ed8a8a0aefff52f0461294c864e64147cb86fd8d))
* **usage:** forecast month-end minutes and compare local budgets ([#21](https://github.com/am3thyzt/gh-actions-cost/issues/21)) ([fb2eec3](https://github.com/am3thyzt/gh-actions-cost/commit/fb2eec3c3ef57e4e3838f75d35921de762117381))
* **web:** add the loopback dashboard server ([#35](https://github.com/am3thyzt/gh-actions-cost/issues/35)) ([fc88d1a](https://github.com/am3thyzt/gh-actions-cost/commit/fc88d1a2d2ed273ebb73250364c05c4419870c71))
* **web:** add the Repositories and Costs views ([#41](https://github.com/am3thyzt/gh-actions-cost/issues/41)) ([08d4a3a](https://github.com/am3thyzt/gh-actions-cost/commit/08d4a3aaa3457918f0d831d863c97e347125aaa1))
* **web:** draw daily and cumulative charts and add the Daily view ([#40](https://github.com/am3thyzt/gh-actions-cost/issues/40)) ([3ee3753](https://github.com/am3thyzt/gh-actions-cost/commit/3ee37536cb5abea2a2d4801854de3462ae980d96))
* **web:** format every dashboard value in Go ([#38](https://github.com/am3thyzt/gh-actions-cost/issues/38)) ([89d5bb6](https://github.com/am3thyzt/gh-actions-cost/commit/89d5bb61d5ce000368d229ef6e7500d3bfc21c8b))
* **web:** replace the preview with the dashboard shell and Overview ([#39](https://github.com/am3thyzt/gh-actions-cost/issues/39)) ([9c111eb](https://github.com/am3thyzt/gh-actions-cost/commit/9c111eb59fb18a558da7b628d3290cd47a71160f))
* **web:** serve monthly reports to the dashboard ([#36](https://github.com/am3thyzt/gh-actions-cost/issues/36)) ([0e611ad](https://github.com/am3thyzt/gh-actions-cost/commit/0e611ad3a1b8970ff22bebb4cf961fb8f0f5cfbe))


### Bug Fixes

* **github:** keep canceled and partial reads out of long-lived cache ([#29](https://github.com/am3thyzt/gh-actions-cost/issues/29)) ([d09a963](https://github.com/am3thyzt/gh-actions-cost/commit/d09a963402947a3b04cf6156f5affaf2bd7fdcb1))
* **tui:** keep short cost details whole and verify every view ([#66](https://github.com/am3thyzt/gh-actions-cost/issues/66)) ([c910e17](https://github.com/am3thyzt/gh-actions-cost/commit/c910e17c47f87297b43fc6740d6a15137e31ff50))
* **tui:** space chart value ticks evenly and add README demos ([#67](https://github.com/am3thyzt/gh-actions-cost/issues/67)) ([2f60332](https://github.com/am3thyzt/gh-actions-cost/commit/2f60332def50362ecb74ae11cc103731b9a98602))
* **web:** keep chart panels within narrow screens ([#68](https://github.com/am3thyzt/gh-actions-cost/issues/68)) ([83dcf8b](https://github.com/am3thyzt/gh-actions-cost/commit/83dcf8b83a1d59ac66226af631ae913f7927ef2c))


### Performance Improvements

* **tui:** keep sorted rows and layouts for large reports ([#65](https://github.com/am3thyzt/gh-actions-cost/issues/65)) ([c6dbe8b](https://github.com/am3thyzt/gh-actions-cost/commit/c6dbe8b2a56ab77ad580c9da928f97f6da5641ad))
