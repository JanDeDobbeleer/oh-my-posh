import { useEffect, useId, useState } from 'react';
import styles from './styles.module.css';

const INSTALLERS = [
  { id: 'windows', label: 'Windows', command: 'winget install JanDeDobbeleer.OhMyPosh --source winget' },
  { id: 'macos', label: 'macOS', command: 'brew install jandedobbeleer/oh-my-posh/oh-my-posh' },
  { id: 'linux', label: 'Linux', command: 'curl -s https://ohmyposh.dev/install.sh | bash -s' },
];

const COPIED_MS = 2000;

function detectInstaller() {
  const { userAgent } = navigator;

  if (userAgent.includes('Mac')) {
    return 'macos';
  }

  if (userAgent.includes('Linux') && !userAgent.includes('Android')) {
    return 'linux';
  }

  return 'windows';
}

export default function InstallPicker() {
  const [installer, setInstaller] = useState('windows');
  const [copyState, setCopyState] = useState('Copy');
  const selectId = useId();
  const { command } = INSTALLERS.find(({ id }) => id === installer);

  useEffect(() => setInstaller(detectInstaller()), []);

  useEffect(() => {
    if (copyState === 'Copy') {
      return undefined;
    }

    const timer = setTimeout(() => setCopyState('Copy'), COPIED_MS);

    return () => clearTimeout(timer);
  }, [copyState]);

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(command);
      setCopyState('Copied');
    } catch {
      setCopyState('Failed');
    }
  };

  return (
    <div className={styles.picker}>
      <label className={styles.label} htmlFor={selectId}>Operating system</label>
      <select
        id={selectId}
        className={styles.select}
        value={installer}
        onChange={(event) => setInstaller(event.target.value)}
      >
        {INSTALLERS.map(({ id, label }) => <option key={id} value={id}>{label}</option>)}
      </select>
      <code className={styles.command} tabIndex={0}>{command}</code>
      <button type="button" className={styles.copy} onClick={copy}>
        <span aria-live="polite">{copyState}</span>
      </button>
    </div>
  );
}
