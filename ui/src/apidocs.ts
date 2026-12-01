// The entry point of the static API reference (apidocs.html, see docs/api-reference-site.md). It is built
// apart from the portal, by 'npm run build:apidocs', and reads its data from api.json next to the page.
import { mount } from "svelte";
import "./app.css";
import { site } from "./lib/site";
import ApiDocsSite from "./ApiDocsSite.svelte";

site.isStatic = true; // before any component reads it

mount(ApiDocsSite, { target: document.getElementById("app")! });
