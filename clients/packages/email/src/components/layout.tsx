import { Body, Container, Head, Html, Text } from "@react-email/components";
import type { ReactNode } from "react";

export function Layout({ children }: { children: ReactNode }) {
	return (
		<Html lang="en">
			<Head />
			<Body style={{ backgroundColor: "#ffffff", color: "#171717", fontFamily: "Arial, sans-serif" }}>
				<Container style={{ maxWidth: "560px", padding: "32px 16px" }}>
					<Text style={{ fontSize: "20px", fontWeight: 700 }}>Kegryn</Text>
					{children}
					<Text style={{ borderTop: "1px solid #eeeeee", color: "#737373", paddingTop: "20px" }}>Kegryn</Text>
				</Container>
			</Body>
		</Html>
	);
}
