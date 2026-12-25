const PROMPT_MS = 1400;
const KEYSTROKE_MS = 55;
const TOOLTIP_MS = 1800;
const ENTER_MS = 200;
const OUTPUT_MS = 60;
const WORK_MS = 1000;
const REST_MS = 3200;

function typingFrames({ command, tooltip }, step) {
  // Shells ask for a tooltip on the space after the command name.
  const tooltipAt = tooltip ? command.indexOf(' ') + 1 : 0;

  return Array.from(command, (_, index) => {
    const typed = index + 1;
    const showTooltip = tooltipAt > 0 && typed >= tooltipAt;

    if (typed === command.length) {
      return { step, typed, showTooltip, duration: ENTER_MS };
    }

    return { step, typed, showTooltip, duration: typed === tooltipAt ? TOOLTIP_MS : KEYSTROKE_MS };
  });
}

// Turns a scene's steps into the frames the terminal plays, so the component only has to hold an
// index. An `entered` frame has run its command and is waiting for the next prompt.
export function buildTimeline(steps) {
  return steps.flatMap((step, index) => {
    if (!step.command) {
      const duration = index === steps.length - 1 ? REST_MS : WORK_MS;

      return [{ step: index, typed: 0, showTooltip: false, duration }];
    }

    return [
      { step: index, typed: 0, showTooltip: false, duration: PROMPT_MS },
      ...typingFrames(step, index),
      { step: index, typed: step.command.length, showTooltip: false, entered: true, duration: OUTPUT_MS },
    ];
  });
}
