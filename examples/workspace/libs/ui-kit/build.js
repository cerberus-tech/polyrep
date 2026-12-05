const fs = require("fs");
const path = require("path");

const root = process.env.POLYREP_ROOT || path.join(__dirname, "../..");
const out = path.join(__dirname, "dist");
fs.mkdirSync(out, { recursive: true });

for (const file of ["button.js", "button.css"]) {
  fs.copyFileSync(path.join(__dirname, file), path.join(out, file));
}

const constants = fs.readFileSync(path.join(root, "libs/proto/dist/constants.js"), "utf8");
fs.writeFileSync(path.join(out, "constants.js"), constants);

const index = `const { Button } = require("./button");
const constants = require("./constants");
module.exports = { Button, constants };
`;
fs.writeFileSync(path.join(out, "index.js"), index);
console.log("ui-kit packaged into dist/");
