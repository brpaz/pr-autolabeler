# Talk to each backend's REST API directly, don't wrap gh/glab/tea

We need to support GitHub, GitLab, Forgejo, and Gitea. The alternative to a native `Backend` interface per platform was shelling out to each platform's official CLI (`gh`, `glab`, `tea`) and parsing its output.

We chose direct REST API calls. Shelling out would require all three CLIs to be present in whatever CI runner invokes this tool, tie us to their output format and version quirks, and add a dependency this tool can't control. Each backend's REST API is stable and documented, so a thin `Backend` interface (list changed files, list/create labels, set labels on a PR) implemented once per backend gives full control with no external runtime dependencies in the distributed binary.
