/** Tiny presentational component used by the web app. */
function Button({ label, onClick }) {
  return {
    type: "button",
    props: { className: "ui-kit-button", onClick, children: label },
  };
}

module.exports = { Button };
