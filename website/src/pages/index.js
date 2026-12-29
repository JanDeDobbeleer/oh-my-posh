import Link from "@docusaurus/Link";
import useDocusaurusContext from "@docusaurus/useDocusaurusContext";
import Layout from "@theme/Layout";
import Head from "@docusaurus/Head";
import hero from "../../generated/hero.json";
import InstallPicker from "../components/InstallPicker";
import SegmentCarousel from "../components/SegmentCarousel";
import Terminal from "../components/Terminal";
import ThemePicker from "../components/ThemePicker";
import styles from "./styles.module.css";

const FEATURES = [
  {
    title: "Take it anywhere",
    description:
      "Write your prompt once and use it in PowerShell, Bash, Zsh, Fish, Nu and more, on Windows, macOS and Linux.",
    link: { to: "/docs/installation/shell", label: "Set up your shell" },
  },
  {
    title: "See it while you type",
    description:
      "Open a theme in the studio and change it until it is yours. The preview follows every edit.",
    link: { to: "/docs/studio", label: "Open the studio" },
  },
  {
    title: "Built for speed",
    description:
      "Written in Go. Segments run concurrently and cache what they find, so your prompt keeps up with you.",
    link: { to: "/docs/configuration/streaming", label: "Read about streaming" },
  },
];

function Home() {
  const { siteConfig } = useDocusaurusContext();

  const websiteJsonLd = JSON.stringify({
    "@context": "https://schema.org",
    "@type": "WebSite",
    "url": "https://ohmyposh.dev/",
    "name": "Oh My Posh",
    "description": siteConfig.tagline,
  });

  const organizationJsonLd = JSON.stringify({
    "@context": "https://schema.org",
    "@type": "Organization",
    "name": "Oh My Posh",
    "url": "https://ohmyposh.dev/",
    "logo": "https://ohmyposh.dev/img/logo.png",
    "description": siteConfig.tagline,
    "sameAs": [
      "https://github.com/JanDeDobbeleer/oh-my-posh",
    ],
  });

  return (
    <Layout title="Home" description={siteConfig.tagline}>
      <Head>
        <script type="application/ld+json" dangerouslySetInnerHTML={{__html: websiteJsonLd}} />
        <script type="application/ld+json" dangerouslySetInnerHTML={{__html: organizationJsonLd}} />
      </Head>
      <main className={styles.page}>
        <header>
          <div className={styles.intro}>
            <h1>One config, every shell</h1>
            <p>
              Oh My Posh is the most customizable and fastest prompt engine for any shell. Free and open source.
            </p>
          </div>
          <Terminal scenes={hero.scenes} fullWidth />
          <div className={styles.install}>
            <Link className="omp-button" to="/docs">Get started</Link>
            <InstallPicker />
            <Link to="/docs/installation/windows">All installation options</Link>
          </div>
        </header>
        <section className={styles.themes}>
          <div>
            <h2>Make it yours</h2>
            <p>Pick a theme and change it until it fits. Point at one to try it on.</p>
            <Link to="/docs/themes">Browse all themes</Link>
          </div>
          <ThemePicker />
        </section>
        <section>
          <SegmentCarousel />
        </section>
        <section className={styles.features}>
          {FEATURES.map(({ title, description, link }) => (
            <div key={title}>
              <h3>{title}</h3>
              <p>{description}</p>
              <Link to={link.to}>{link.label}</Link>
            </div>
          ))}
        </section>
      </main>
    </Layout>
  );
}

export default Home;
