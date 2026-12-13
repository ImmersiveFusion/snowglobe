# Where Snowglobe Runs

A board of real Snowglobe deployments. To add yours, see [Add your deployment](CONTRIBUTING.md#add-your-deployment).

## The deployments

### Immersive Fusion: live public demo grids

- **Where it runs:** the Immersive Fusion cloud, as seven always-on workloads on Kubernetes, deployed declaratively via GitOps (Argo CD).
- **What for:** seven public demo grids, each a separate Snowglobe deployment streaming live OpenTelemetry traces, logs and metrics into [DeepCube™](https://docs.deepcube.ai). Each grid is tuned to tell one story:
  - **traditional-clean**: a healthy e-commerce platform, the calm, mostly-green reference graph.
  - **ai-flagship**: an AI-native application, with a RAG pipeline, an AI chatbot, content moderation and a multi-step agent emitting OTel GenAI spans.
  - **blended**: classic microservices and AI services sharing one trace graph, with error traffic.
  - **phantom**: dead consumers, so the platform infers the missing ("phantom") services from the topology.
  - **ai-clean**: the agentic topology at a low error rate.
  - **traditional**: the full traditional platform with no AI tier at all. The AI services are absent, not failing.
  - **incident**: maximum errors plus dead consumers, for root-cause and incident-response demos.
- **Flavor:** the container `immersivefusion/snowglobe`, pinned by tag in GitOps and bumped by Renovate; one Kubernetes Deployment per grid, each shipping to `otlp.deepcube.ai:443`. The three densest grids (ai-clean, traditional, incident) run at a low `-level` so the 3D player stays smooth while all seven run side by side.
- **Link:** watch the grids live on Twitch at [twitch.tv/deepcubelive](https://www.twitch.tv/deepcubelive).
