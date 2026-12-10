import featuredSettlement640 from '../assets/settlements/featured-settlement-640.webp'
import featuredSettlement1280 from '../assets/settlements/featured-settlement-1280.webp'
import featuredSettlement1920 from '../assets/settlements/featured-settlement-1920.webp'

export const siteContent = {
  server: {
    name: 'Overworld Atlas',
    address: '51.161.199.235:25584',
    description:
      'A long-running private Fabric survival world built around ambitious projects, shared history, and plans that rarely survive first contact.',
    blueMapUrl: 'http://51.161.199.235:25674/',
    blueMapHomeHash: '#updatedgs:-1292:121:957:0:-3.14:1.38:0:0:free',
    blueMapFullHash: '#updatedgs:-1209:18:998:430:0:0:0:0:perspective',
    blueMapOverworldId: 'updatedgs',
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
