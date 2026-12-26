import prompts from '../../../generated/segment-prompts.json';
import Card from '../Card';
import styles from './styles.module.css';

function AuthIcon({ label }) {
  return (
    <svg className={styles.auth} viewBox="0 0 24 24" width="15" height="15" role="img" aria-label={label}>
      <title>{label}</title>
      <path d="M7 11V7a5 5 0 0 1 10 0v4M5 11h14v10H5z" />
    </svg>
  );
}

export default function SegmentCard({ segment, showTemplate = false, authLabel }) {
  const { prompt, template } = prompts[segment.id];

  return (
    <Card
      to={`/docs/segments/${segment.group}/${segment.id}`}
      preview={prompt ? <span dangerouslySetInnerHTML={{ __html: prompt }} /> : segment.type}
      name={segment.name}
      badge={authLabel && <AuthIcon label={authLabel} />}
      type={segment.type}
      description={segment.description}
      template={showTemplate ? template?.trim() : undefined}
      large={showTemplate}
    />
  );
}
