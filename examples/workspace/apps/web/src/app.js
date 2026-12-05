/* React-flavored UI composition. The demo build ships this as plain JS. */
const { Button, constants } = require("../../libs/ui-kit/dist");

function App() {
  return {
    type: "main",
    props: {
      children: [
        { type: "h1", props: { children: "polyrep" } },
        {
          type: "p",
          props: {
            children: `Talking to ${constants.SERVICE} v${constants.VERSION} at ${constants.HELLO_PATH}`,
          },
        },
        Button({ label: "Say hello", onClick: () => fetch(constants.HELLO_PATH) }),
      ],
    },
  };
}

module.exports = { App };
