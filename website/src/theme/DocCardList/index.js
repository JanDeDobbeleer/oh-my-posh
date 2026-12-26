/**
 * Replaces @docusaurus/theme-classic's DocCardList, which every generated index page renders, so
 * those pages show the same cards as the segment catalog. It draws the cards itself instead of
 * going through DocCard: upstream's falls back to an item count for a category, and no page here
 * should state how many of something there are.
 */
import {
  filterDocCardListItems,
  findFirstSidebarItemLink,
  useCurrentSidebarSiblings,
  useDocById,
} from '@docusaurus/plugin-content-docs/client';
import { usePluginData } from '@docusaurus/useGlobalData';
import Card, { CardGrid } from '@site/src/components/Card';
import SegmentCard from '@site/src/components/SegmentCard';

function PageCard({ item }) {
  const doc = useDocById(item.docId);

  return (
    <Card
      to={item.type === 'category' ? findFirstSidebarItemLink(item) : item.href}
      preview={item.customProps?.preview ?? item.label}
      name={item.label}
      description={item.description ?? doc?.description}
    />
  );
}

function SidebarCard({ item }) {
  const { segments, authTiers } = usePluginData('oh-my-posh-segments');
  const segment = segments.find(({ group, id }) => item.docId === `segments/${group}/${id}`);

  if (!segment) {
    return <PageCard item={item} />;
  }

  const authLabel = authTiers.find(({ id }) => id === segment.auth)?.label;

  return <SegmentCard segment={segment} authLabel={authLabel} />;
}

function SiblingCards() {
  return <DocCardList items={useCurrentSidebarSiblings()} />;
}

export default function DocCardList({ items }) {
  if (!items) {
    return <SiblingCards />;
  }

  return (
    <CardGrid>
      {filterDocCardListItems(items).map((item) => (
        <SidebarCard key={item.docId ?? item.href ?? item.label} item={item} />
      ))}
    </CardGrid>
  );
}
