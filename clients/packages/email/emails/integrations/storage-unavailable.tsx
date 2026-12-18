import { Button, Heading, Text } from "react-email";
import {
  buttonStyle,
  headingStyle,
  Layout,
  textStyle,
} from "../../components/layout";

export interface StorageUnavailableProps {
  organization: string;
  storage: string;
  detectedAt: string;
  storageUrl: string;
}

export default function StorageUnavailable({
  organization,
  storage,
  detectedAt,
  storageUrl,
}: StorageUnavailableProps) {
  return (
    <Layout preview="Storage integration unavailable">
      <Heading as="h1" style={headingStyle}>
        Storage integration unavailable
      </Heading>
      <Text style={textStyle}>
        Kegryn detected a connectivity issue with {storage} in {organization}.
      </Text>
      <Text style={textStyle}>Detected at: {detectedAt}.</Text>
      <Text style={textStyle}>
        Review the storage configuration and provider availability. Recording or
        export operations that depend on this integration may be affected.
      </Text>
      <Button className="action" href={storageUrl} style={buttonStyle}>
        Review storage
      </Button>
    </Layout>
  );
}

StorageUnavailable.PreviewProps = {
  organization: "Example Organization",
  storage: "Example storage",
  detectedAt: "12 Dec 2026, 19:00 UTC",
  storageUrl: "https://example.com/console",
} satisfies StorageUnavailableProps;
