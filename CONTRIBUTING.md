# Contributing to the ORC plugin for AppMagic

This repository follows the [ORC contributing guide](https://github.com/layerai/orc/blob/main/CONTRIBUTING.md):
the same Code of Conduct, pull request process and [DCO](https://developercertificate.org/) sign-off
(`git commit -s`). What is specific here:

- The plugin is a thin, read-only client of AppMagic's API. It maps feed sources to API
  requests and gives list responses stable item IDs; it does not interpret the data.
- Never commit API credentials or data from an AppMagic account. Tests run against a fake of the API.
- Problems with AppMagic's data or API go to AppMagic; problems with this plugin go to this
  repository's issues.

## License

By contributing, you agree that your contributions are licensed under the [Apache License 2.0](LICENSE).
