import { Fragment, useEffect, useMemo, useRef, useState } from 'react';
import classnames from 'classnames';
import { buildTimeline, countLines } from './timeline.mjs';
import styles from './styles.module.css';

const MAX_LINES = 10;
const CELL_EM = 0.5455;

// How much of the line its prompts and `text` take up. Every prompt states its own width in em.
function widthInEm(prompts, text) {
  const widths = [...prompts.join('').matchAll(/<svg [^>]*?width="([\d.]+)em"/g)].map(([, width]) => Number(width));

  return widths.reduce((sum, width) => sum + width, text.length * CELL_EM);
}

function Prompt({ svg, className }) {
  if (!svg) {
    return null;
  }

  return <span className={className} dangerouslySetInnerHTML={{ __html: svg }} />;
}

function PromptRows({ rows = [] }) {
  return rows.map(({ left, fill, right }, index) => (
    <div key={index} className={styles.row}>
      <Prompt svg={left} />
      <Prompt svg={fill} className={styles.fill} />
      <Prompt svg={right} className={styles.rowEnd} />
    </div>
  ));
}

// Every line after the first starts with the secondary prompt.
function Command({ text, secondary }) {
  return text.split('\n').map((line, index) => (
    <Fragment key={index}>
      {index > 0 && '\n'}
      {index > 0 && <Prompt svg={secondary} />}
      {line}
    </Fragment>
  ));
}

function RightPrompt({ svg, left = '', text = '', ownLine }) {
  if (!svg) {
    return null;
  }

  // The extra cell is the cursor's.
  const line = widthInEm([left, svg], `${text.split('\n')[0]} `);

  return (
    <span
      className={classnames(styles.right, { [styles.ownLine]: ownLine })}
      style={{ '--line-width': `${line}em` }}
      dangerouslySetInnerHTML={{ __html: svg }}
    />
  );
}

// Without a transient prompt, the shell leaves the full prompt where it was.
function FinishedCommand({ step, keepRight }) {
  return (
    <>
      {!step.transient && <PromptRows rows={step.above} />}
      <div className={styles.line}>
        <Prompt svg={step.transient ?? step.left} />
        <Command text={step.command} secondary={step.secondary} />
        {!step.transient && (
          <RightPrompt svg={step.right} left={step.left} text={step.command} ownLine={keepRight} />
        )}
      </div>
      {step.output?.map((line, index) => (
        <div key={index} className={styles.output}>{line}</div>
      ))}
    </>
  );
}

function ActivePrompt({ step, frame, keepRight }) {
  const { above, left, right } = frame.prompt === 'left' ? step : step[frame.prompt];
  const typed = step.command?.slice(0, frame.typed) ?? '';

  return (
    <>
      <PromptRows rows={above} />
      <div className={styles.line}>
        <Prompt svg={left} />
        <Command text={typed} secondary={step.secondary} />
        <span className={styles.cursor} />
        <RightPrompt
          svg={frame.showTooltip ? step.tooltip : right}
          left={left}
          text={typed}
          ownLine={frame.showTooltip || keepRight}
        />
      </div>
    </>
  );
}

function ShellScreen({ steps, frame, keepRight }) {
  const finishedSteps = steps.slice(0, frame.entered ? frame.step + 1 : frame.step);

  return (
    <div className={styles.lines}>
      {finishedSteps.map((step, index) => (
        <FinishedCommand key={index} step={step} keepRight={keepRight} />
      ))}
      {!frame.entered && <ActivePrompt step={steps[frame.step]} frame={frame} keepRight={keepRight} />}
    </div>
  );
}

function AgentStep({ step, submitted }) {
  return (
    <>
      {step.output?.map(({ action, target, detail }) => (
        <div key={`${action} ${target}`} className={styles.line}>
          {action && <strong>{action} </strong>}
          {target}
          {detail && <span className={styles.detail}> {detail}</span>}
        </div>
      ))}
      {submitted && <div className={styles.request}>❯ {step.command}</div>}
    </>
  );
}

function Picker({ title, options, selected }) {
  return (
    <>
      <strong>{title}</strong>
      {options.map((option) => (
        <div key={option} className={option === selected ? styles.selected : styles.detail}>
          {option === selected ? '❯' : ' '} {option}
        </div>
      ))}
    </>
  );
}

function AgentScreen({ steps, frame }) {
  const current = steps[frame.step];
  const working = !current.command && !current.picker && frame.step < steps.length - 1;

  return (
    <>
      <div className={styles.transcript}>
        <div className={styles.lines}>
          {steps.slice(0, frame.step + 1).map((step, index) => (
            <AgentStep
              key={index}
              step={step}
              submitted={step.command && (index < frame.step || frame.entered)}
            />
          ))}
          {current.picker && <Picker {...current.picker} />}
          {working && <div className={styles.thinking}>Thinking…</div>}
        </div>
      </div>
      <div className={styles.input}>
        {!frame.entered && current.command?.slice(0, frame.typed)}
        <span className={styles.cursor} />
      </div>
      <div className={styles.line}>
        <Prompt svg={current.left} />
        <RightPrompt svg={current.right} left={current.left} ownLine />
      </div>
    </>
  );
}

function useInView(ref) {
  const [inView, setInView] = useState(false);

  useEffect(() => {
    const observer = new IntersectionObserver(([entry]) => setInView(entry.isIntersecting), { threshold: 0.3 });
    observer.observe(ref.current);

    return () => observer.disconnect();
  }, [ref]);

  return inView;
}

function Tabs({ scenes, selected, onSelect }) {
  const tabsRef = useRef(null);

  // scrollIntoView would also scroll the page, every time the animation moves to the next scene.
  useEffect(() => {
    const tabs = tabsRef.current;
    const tab = tabs.children[selected];
    tabs.scrollLeft = tab.offsetLeft - tabs.offsetLeft - (tabs.clientWidth - tab.offsetWidth) / 2;
  }, [selected]);

  return (
    <div ref={tabsRef} className={styles.scenes} role="group" aria-label="Terminal demos">
      {scenes.map(({ id, label }, index) => (
        <button
          key={id}
          type="button"
          className={styles.scene}
          aria-pressed={index === selected}
          onClick={() => onSelect(index)}
        >
          {label}
        </button>
      ))}
    </div>
  );
}

// Import the scenes statically, so the first prompt is in the page's HTML before any script runs.
export default function Terminal({ scenes, fullWidth = false }) {
  const [position, setPosition] = useState({ scene: 0, frame: 0 });
  const [playing, setPlaying] = useState(true);
  const windowRef = useRef(null);
  const inView = useInView(windowRef);

  const scene = scenes[position.scene];
  const timeline = useMemo(() => buildTimeline(scene.steps), [scene]);
  const frame = timeline[position.frame];
  const animated = scenes.length > 1 || timeline.length > 1;
  const Screen = scene.agent ? AgentScreen : ShellScreen;

  useEffect(() => {
    if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
      setPlaying(false);
      setPosition({ scene: 0, frame: buildTimeline(scenes[0].steps).length - 1 });
    }
  }, [scenes]);

  useEffect(() => {
    if (!animated || !playing || !inView) {
      return undefined;
    }

    const timer = setTimeout(() => {
      setPosition(({ scene: current, frame: index }) => {
        if (index + 1 < timeline.length) {
          return { scene: current, frame: index + 1 };
        }

        return { scene: (current + 1) % scenes.length, frame: 0 };
      });
    }, frame.duration);

    return () => clearTimeout(timer);
  }, [animated, playing, inView, timeline, frame, scenes]);

  // Paused, a scene has no way to play to its end, so it opens on the finished terminal.
  const showScene = (index) => {
    setPosition({ scene: index, frame: playing ? 0 : buildTimeline(scenes[index].steps).length - 1 });
  };

  return (
    <div
      ref={windowRef}
      className={classnames('omp-frame', 'omp-dark-window', styles.window, { [styles.fullWidth]: fullWidth })}
      style={{ '--terminal-lines': countLines(scenes, MAX_LINES) }}
    >
      <div className={classnames('omp-frame-bar', styles.titleBar)}>
        {animated && (
          <button
            type="button"
            className={styles.toggle}
            aria-label={playing ? 'Pause the animation' : 'Play the animation'}
            onClick={() => setPlaying(!playing)}
          >
            <svg viewBox="0 0 16 16" width="14" height="14" fill="currentColor" aria-hidden="true">
              <path d={playing ? 'M3 2h4v12H3zM9 2h4v12H9z' : 'M4 2l10 6-10 6z'} />
            </svg>
          </button>
        )}
        {scenes.length > 1 ? (
          <Tabs scenes={scenes} selected={position.scene} onSelect={showScene} />
        ) : (
          <span className={styles.title}>{scene.steps[frame.step].title || scene.label}</span>
        )}
        <span className="omp-frame-controls" aria-hidden="true">− □ ×</span>
      </div>
      <div className={styles.screen} aria-hidden="true">
        <Screen steps={scene.steps} frame={frame} keepRight={scene.keepRight} />
      </div>
    </div>
  );
}
