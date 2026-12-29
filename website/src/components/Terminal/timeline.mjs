const PROMPT_MS = 1400;
const KEYSTROKE_MS = 55;
const TOOLTIP_MS = 1800;
const INVALID_MS = 900;
const SLOW_MS = 1600;
const ENTER_MS = 200;
const OUTPUT_MS = 60;
const WORK_MS = 1000;
const REST_MS = 3200;

// A shell that draws a placeholder lets you type meanwhile, so the prompt fills in a few keys later.
const KEYS_BEFORE_READY = 6;

// What PowerShell reports as an error while you are still typing: an open quote or an empty pipe.
function isInvalid(line) {
  return line.split('"').length % 2 === 0 || line.trimEnd().endsWith('|');
}

function typingFrames({ command, tooltip, invalid, pending, unfinished }, step) {
  // Shells ask for a tooltip on the space after the command name.
  const tooltipAt = tooltip ? command.indexOf(' ') + 1 : 0;

  const promptAt = (typed) => {
    if (invalid && isInvalid(command.slice(0, typed))) {
      return 'invalid';
    }

    return pending?.left && typed < KEYS_BEFORE_READY ? 'pending' : 'left';
  };

  const durationAt = (typed) => {
    if (typed === command.length) {
      return unfinished ? REST_MS : ENTER_MS;
    }

    if (typed === tooltipAt) {
      return TOOLTIP_MS;
    }

    return promptAt(typed) === 'invalid' && promptAt(typed - 1) !== 'invalid' ? INVALID_MS : KEYSTROKE_MS;
  };

  return Array.from(command, (_, index) => {
    const typed = index + 1;

    return {
      step,
      typed,
      showTooltip: tooltipAt > 0 && typed >= tooltipAt,
      prompt: promptAt(typed),
      duration: durationAt(typed),
    };
  });
}

function promptFrames({ command, pending }, step, isLast) {
  const frame = { step, typed: 0, showTooltip: false };
  const slow = pending ? [{ ...frame, prompt: 'pending', duration: SLOW_MS }] : [];

  if (command) {
    return pending?.left ? slow : [...slow, { ...frame, prompt: 'left', duration: PROMPT_MS }];
  }

  return [...slow, { ...frame, prompt: 'left', duration: isLast ? REST_MS : WORK_MS }];
}

// Turns a scene's steps into the frames the terminal plays, so the component only has to hold an
// index. A frame's `prompt` names which of the step's prompts is on screen. An `entered` frame has
// run its command and is waiting for the next prompt.
export function buildTimeline(steps) {
  return steps.flatMap((step, index) => {
    const frames = promptFrames(step, index, index === steps.length - 1);

    if (!step.command) {
      return frames;
    }

    const typed = [...frames, ...typingFrames(step, index)];

    if (step.unfinished) {
      return typed;
    }

    return [
      ...typed,
      { step: index, typed: step.command.length, showTooltip: false, prompt: 'left', entered: true, duration: OUTPUT_MS },
    ];
  });
}

// How many lines the terminal has to show for every scene to fit, up to `maximum`.
export function countLines(scenes, maximum) {
  const lineCounts = scenes.map(({ agent, lines: stated, steps }) => {
    if (agent) {
      return maximum;
    }

    if (stated) {
      return stated;
    }

    return steps.reduce((lines, { above = [], transient, command = '', output = [] }) => (
      lines + (transient ? 0 : above.length) + command.split('\n').length + output.length
    ), 0);
  });

  return Math.min(maximum, Math.max(...lineCounts));
}
