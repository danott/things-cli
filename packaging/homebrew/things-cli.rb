# The things-cli formula for danott/homebrew-tap.
#
# The release workflow (.github/workflows/release.yml) fills in @VERSION@ and
# @SHA256@ for each v* tag and commits the result to the tap as
# Formula/things-cli.rb. Change the formula here, not in the tap.
class ThingsCli < Formula
  desc "CLI and MCP server for Things 3"
  homepage "https://github.com/danott/things-cli"
  url "https://github.com/danott/things-cli/archive/refs/tags/v@VERSION@.tar.gz"
  sha256 "@SHA256@"
  license "MIT"
  head "https://github.com/danott/things-cli.git", branch: "main"

  depends_on "go" => :build
  depends_on :macos

  def install
    # mattn/go-sqlite3 needs cgo.
    ENV["CGO_ENABLED"] = "1"
    system "go", "build", *std_go_args(ldflags: "-s -w -X main.version=#{version}", output: bin/"things")
    generate_completions_from_executable(bin/"things", "completion", shell_parameter_format: :cobra)
  end

  def caveats
    <<~EOS
      To give Claude Code the things skill and MCP server:
        things setup claude
    EOS
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/things --version")
  end
end
