import featuredSettlement640 from '../assets/settlements/featured-settlement-640.webp'
import featuredSettlement1280 from '../assets/settlements/featured-settlement-1280.webp'
import featuredSettlement1920 from '../assets/settlements/featured-settlement-1920.webp'

export type ScreenshotPreview = {
  id: string
  title: string
  contributor: string
  capturedAt: string
  dateLabel: string
  alt: string
  tone: 'dawn' | 'cavern' | 'harbour' | 'nether' | 'snow' | 'village'
}

export const siteContent = {
  server: {
    name: 'Overworld Atlas',
    address: '51.161.199.235:25584',
    description:
      'A long-running private Fabric survival world built around ambitious projects, shared history, and plans that rarely survive first contact.',
    blueMapUrl: 'http://51.161.199.235:25674/',
    blueMapHomeHash: '#updatedgs:-1292:121:957:0:-3.14:1.38:0:0:free',
    blueMapFullHash: '#updatedgs:-1209:18:998:430:0:0:0:0:perspective',
  },
  settlement: {
    name: 'Goon Mountain',
    coordinates: '-1129, 119, 1030',
    dimension: 'Overworld',
    description: 'The promised land',
    imageSrc: featuredSettlement1280,
    imageSrcSet: `${featuredSettlement640} 640w, ${featuredSettlement1280} 1280w, ${featuredSettlement1920} 1920w`,
    imageSizes: '(max-width: 72rem) 100vw, 44vw',
    imageWidth: 1280,
    imageHeight: 720,
    imageAlt:
      "A path through Goon Mountain, with Ethan's hole beside the route and the greenhouse and trading hall visible in the background.",
  },
} as const

export const screenshots: ScreenshotPreview[] = [
  {
    id: 'first-light',
    title: 'First light over the ridge',
    contributor: 'StoneLark',
    capturedAt: '2026-07-26',
    dateLabel: '26 July 2026',
    alt: 'Placeholder view of sunrise breaking over a blocky mountain ridge',
    tone: 'dawn',
  },
  {
    id: 'deep-line',
    title: 'The deep slate line',
    contributor: 'QuarryKid',
    capturedAt: '2026-07-18',
    dateLabel: '18 July 2026',
    alt: 'Placeholder view of a lantern-lit tunnel through deep slate',
    tone: 'cavern',
  },
  {
    id: 'western-harbour',
    title: 'Western harbour study',
    contributor: 'AshenFox',
    capturedAt: '2026-07-10',
    dateLabel: '10 July 2026',
    alt: 'Placeholder view of timber docks and boats at the western harbour',
    tone: 'harbour',
  },
  {
    id: 'nether-crossing',
    title: 'Nether crossing',
    contributor: 'CopperWren',
    capturedAt: '2026-06-27',
    dateLabel: '27 June 2026',
    alt: 'Placeholder view of a long bridge crossing a glowing Nether cavern',
    tone: 'nether',
  },
  {
    id: 'snow-road',
    title: 'Road beyond the snow line',
    contributor: 'MossByte',
    capturedAt: '2026-06-16',
    dateLabel: '16 June 2026',
    alt: 'Placeholder view of a road cutting through a snowy forest',
    tone: 'snow',
  },
  {
    id: 'market-evening',
    title: 'Market at evening',
    contributor: 'LanternLad',
    capturedAt: '2026-06-04',
    dateLabel: '4 June 2026',
    alt: 'Placeholder view of a village market lit by hanging lanterns',
    tone: 'village',
  },
]
