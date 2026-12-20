// Temporary probe for entire-brain #322 (seed prompt through npm .cmd shims).
// Records exactly what an npm-installed agent receives, then answers like a
// seed agent so the Brain side completes normally.
const fs = require("fs");

module.exports = function run(name) {
  const argv = process.argv.slice(2);
  const chunks = [];
  process.stdin.on("data", (c) => chunks.push(c));
  process.stdin.on("end", () => {
    const record = { name, argv, stdin: Buffer.concat(chunks).toString("utf8") };
    const i = argv.indexOf("--system-prompt-file");
    if (i >= 0 && i + 1 < argv.length) {
      try {
        record.system_prompt_file_content = fs.readFileSync(argv[i + 1], "utf8");
      } catch (err) {
        record.system_prompt_file_error = String(err);
      }
    }
    if (process.env.PROBE322_OUT) {
      fs.writeFileSync(process.env.PROBE322_OUT, JSON.stringify(record));
    }
    process.stdout.write(
      JSON.stringify({
        schema_version: 1,
        status: "success",
        model: "probe-" + name,
        artifacts: { "quick-overview.md": "# Quick Overview\n" },
        warnings: [],
      })
    );
  });
};
