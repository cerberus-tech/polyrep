const fs = require("fs");
const path = require("path");

const root = process.env.POLYREP_ROOT || path.join(__dirname, "../..");
const out = path.join(__dirname, "dist");
fs.mkdirSync(out, { recursive: true });

const uiKit = path.join(root, "libs/ui-kit/dist");
const appSrc = fs.readFileSync(path.join(__dirname, "src/app.js"), "utf8");
const button = fs.readFileSync(path.join(uiKit, "button.js"), "utf8");
const constants = fs.readFileSync(path.join(uiKit, "constants.js"), "utf8");

const bundle = `/* bundled by apps/web/build.js */
${constants.replace("module.exports", "const __proto =")}
${button.replace("module.exports", "const __ui =")}
const { Button } = __ui;
const constants = __proto;
${appSrc.replace(/const \{ Button, constants \} = require\([^)]+\);/, "").replace("module.exports = { App };", "")}
const root = document.getElementById("root");
const tree = App();
root.innerHTML = "<h1>polyrep</h1><p>Talking to " + constants.SERVICE +
  " v" + constants.VERSION + " at " + constants.HELLO_PATH + "</p>" +
  "<button class=\\"ui-kit-button\\">Say hello</button>";
`;

fs.writeFileSync(path.join(out, "app.js"), bundle);
fs.copyFileSync(path.join(__dirname, "index.html"), path.join(out, "index.html"));
fs.copyFileSync(path.join(__dirname, "src/styles.css"), path.join(out, "styles.css"));
fs.copyFileSync(path.join(uiKit, "button.css"), path.join(out, "button.css"));
fs.appendFileSync(path.join(out, "styles.css"), "\n" + fs.readFileSync(path.join(out, "button.css"), "utf8"));
console.log("web bundled into dist/");
