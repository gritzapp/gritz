# Changelog

## [6.0.0](https://github.com/gritzapp/gritz/compare/v5.10.0...v6.0.0) (2027-01-01)


### ⚠ BREAKING CHANGES

* **a2a:** context IDs clients chose stop working, and a message with an unknown context ID is rejected instead of creating a task.
* **agent:** a gritzrpc agent that speaks protocol v1 must set `protocol: 1` in its workspace's gritzrpc config; without it the agent receives v2 run/start params.
* remove the get_my_task agent tool ([#2655](https://github.com/gritzapp/gritz/issues/2655))
* rename the schedule.fired schedule attr to name ([#2618](https://github.com/gritzapp/gritz/issues/2618))
* **scheduler:** AgentSchedule.prompt is removed; a schedule's instruction is the prompt of a trigger on schedule.fired.

### Features

* **a2a:** add actors that name a task and messages addressed to one ([#2791](https://github.com/gritzapp/gritz/issues/2791)) ([80f1451](https://github.com/gritzapp/gritz/commit/80f14511f91e61273a317d918a2254d671c99126))
* **a2a:** fail a task's A2A tasks when it fails or is archived ([#2753](https://github.com/gritzapp/gritz/issues/2753)) ([44ec516](https://github.com/gritzapp/gritz/commit/44ec516fecd887c07427badf690c152721b91449))
* **a2a:** get, list and cancel A2A tasks, and record reports on the timeline ([#2763](https://github.com/gritzapp/gritz/issues/2763)) ([39d5e98](https://github.com/gritzapp/gritz/commit/39d5e9833b1787535476fb7fe8cc5fb2d69fc9fd))
* **a2a:** give every task a context ID ([#2848](https://github.com/gritzapp/gritz/issues/2848)) ([479c036](https://github.com/gritzapp/gritz/commit/479c0366bea686205583dd67271a65e06f20486c))
* **a2a:** give every task the tools to list, message and cancel agents ([#2796](https://github.com/gritzapp/gritz/issues/2796)) ([af64f83](https://github.com/gritzapp/gritz/commit/af64f838dd7d559c085284434132bdabcaf67e2e))
* **a2a:** give every task the update_a2a_task tool ([#2789](https://github.com/gritzapp/gritz/issues/2789)) ([3c02f1d](https://github.com/gritzapp/gritz/commit/3c02f1da80802d5137afdf6dcdc13cf6e827859d))
* **a2a:** let a task cancel its calls, and cancel them when it is archived ([#2795](https://github.com/gritzapp/gritz/issues/2795)) ([4ab6971](https://github.com/gritzapp/gritz/commit/4ab6971c3e8e970f30b7bb1ca9525e93dfca68fd))
* **a2a:** let a task send A2A messages to the agents its agent lists ([#2792](https://github.com/gritzapp/gritz/issues/2792)) ([931824f](https://github.com/gritzapp/gritz/commit/931824f90887e19038230aa6fa59377edb5b55ba))
* **a2a:** let agents update their A2A tasks ([#2752](https://github.com/gritzapp/gritz/issues/2752)) ([e380071](https://github.com/gritzapp/gritz/commit/e3800718110160143ed805650bbe3d42b36e5bcc))
* **a2a:** register the a2a.context link type and a2a event types ([#2750](https://github.com/gritzapp/gritz/issues/2750)) ([7021926](https://github.com/gritzapp/gritz/commit/70219260ea1681758081575382ba9aeef07e5c7f))
* **a2a:** restart a task whose run stops without reporting on its A2A tasks ([#2754](https://github.com/gritzapp/gritz/issues/2754)) ([118782f](https://github.com/gritzapp/gritz/commit/118782f55b94bae6607b4c7d9605edf708c38739))
* **a2a:** return the gritz task URL in A2A task metadata ([#2806](https://github.com/gritzapp/gritz/issues/2806)) ([448e669](https://github.com/gritzapp/gritz/commit/448e6694185f5e20873667a4c6299016bbc731ce))
* **a2a:** route A2A work to tasks by context ID ([#2849](https://github.com/gritzapp/gritz/issues/2849)) ([63ed36e](https://github.com/gritzapp/gritz/commit/63ed36efb80b7755a5b483377d5931d917a191fd))
* **a2a:** serve the A2A endpoint and agent card ([#2751](https://github.com/gritzapp/gritz/issues/2751)) ([05d542a](https://github.com/gritzapp/gritz/commit/05d542acef4a79f2d3dd9f1d454b436d5988a463))
* **a2a:** take A2A out of the event router ([#2767](https://github.com/gritzapp/gritz/issues/2767)) ([7429e1e](https://github.com/gritzapp/gritz/commit/7429e1ef14e2423629b431bb658d3fb1dd90b5e3))
* **a2a:** tell the caller task when a call needs input or ends ([#2793](https://github.com/gritzapp/gritz/issues/2793)) ([448d5be](https://github.com/gritzapp/gritz/commit/448d5be682a82574ebfec8a8656d478bbf84aa5d))
* **a2a:** title A2A tasks with the client's first message ([#2771](https://github.com/gritzapp/gritz/issues/2771)) ([4fb75b3](https://github.com/gritzapp/gritz/commit/4fb75b3d342b52c1e6c8e05a436a67ec44238ddf))
* add the message event arm and its core readers ([#2680](https://github.com/gritzapp/gritz/issues/2680)) ([003cfb3](https://github.com/gritzapp/gritz/commit/003cfb3b9b8e471de4f03f38f1d9191890673a39))
* add the Reply RPC and the agent's reply tool ([#2683](https://github.com/gritzapp/gritz/issues/2683)) ([f279947](https://github.com/gritzapp/gritz/commit/f27994732540d2a323a561915f87c2d195e30e81))
* **agentmcp:** add the disable_link agent tool and show link ids ([#2664](https://github.com/gritzapp/gritz/issues/2664)) ([723c4df](https://github.com/gritzapp/gritz/commit/723c4dfc42a29f77744ad1d7bbdb0b8751341aea))
* **agents:** add a description shown to A2A callers ([#2805](https://github.com/gritzapp/gritz/issues/2805)) ([c4bbce3](https://github.com/gritzapp/gritz/commit/c4bbce31b4d0a84866f8199a0770ca2092b29357))
* **agents:** add the list of agents an agent's tasks may call ([#2790](https://github.com/gritzapp/gritz/issues/2790)) ([0af9c83](https://github.com/gritzapp/gritz/commit/0af9c83db0240ed5315acf674cd19bfc84db0307))
* **agents:** autolink list on link kinds, with schedule references ([#2743](https://github.com/gritzapp/gritz/issues/2743)) ([980d377](https://github.com/gritzapp/gritz/commit/980d377abec6b7365d002fbdf9730815aa2654d0))
* **agent:** send gritzrpc v2 by default ([#2834](https://github.com/gritzapp/gritz/issues/2834)) ([07fe205](https://github.com/gritzapp/gritz/commit/07fe205c9d990c68cf25f2234a7f4bd491820d4e))
* **agent:** show the task's A2A context ID in its prompt ([#2850](https://github.com/gritzapp/gritz/issues/2850)) ([fcac6b6](https://github.com/gritzapp/gritz/commit/fcac6b6d9924dfc23a9c021f043af2db67d20737))
* **agents:** link new tasks to their agent's autolinks ([#2746](https://github.com/gritzapp/gritz/issues/2746)) ([dfd71dd](https://github.com/gritzapp/gritz/commit/dfd71ddc00925981b0a2f914659f2da754d81a19))
* **api:** add the DisableLink RPC ([#2663](https://github.com/gritzapp/gritz/issues/2663)) ([04ea42c](https://github.com/gritzapp/gritz/commit/04ea42c1bb008d6ed72bf38b74299b8213e2e81a))
* **apiserver:** route TestEvent fire and FireSchedule through eventqueue.Routing ([#2635](https://github.com/gritzapp/gritz/issues/2635)) ([460f6f1](https://github.com/gritzapp/gritz/commit/460f6f1a302fcfcf524964238b04f7d5d8916f4e))
* **auth:** store web UI sessions in Postgres ([#2711](https://github.com/gritzapp/gritz/issues/2711)) ([c999471](https://github.com/gritzapp/gritz/commit/c9994713862a78a4b4389af9316475183034b4e3))
* **auth:** sweep expired web UI sessions ([#2712](https://github.com/gritzapp/gritz/issues/2712)) ([7b1ba1b](https://github.com/gritzapp/gritz/commit/7b1ba1b9bfdc95f57cc5a1bfa516efc94579a752))
* **cli:** add gritz task wait ([#2694](https://github.com/gritzapp/gritz/issues/2694)) ([ac5028a](https://github.com/gritzapp/gritz/commit/ac5028a069c973ef074f8df962acdd7adc5a4505))
* **compat:** reject gritz clients released before Gritz-Compat ([#2815](https://github.com/gritzapp/gritz/issues/2815)) ([5bf58de](https://github.com/gritzapp/gritz/commit/5bf58deb614f2ea2ba1e1437903a63a2be34a432))
* convert instructions and reports to messages and retire the old types ([#2687](https://github.com/gritzapp/gritz/issues/2687)) ([f9beb2e](https://github.com/gritzapp/gritz/commit/f9beb2e9008fca86cd1a2668415a809fd2ce88ff))
* **eventqueue:** add the route worker ([#2633](https://github.com/gritzapp/gritz/issues/2633)) ([e0fd6d1](https://github.com/gritzapp/gritz/commit/e0fd6d13f3eed275454db5d5f8d776195d29cc9b))
* **eventqueue:** enqueue webhook events and add GitHub reactions as jobs ([#2634](https://github.com/gritzapp/gritz/issues/2634)) ([1d9028e](https://github.com/gritzapp/gritz/commit/1d9028e341434fec1e043a44ff0a19c33fe75ca0))
* **eventrouter:** add the gritz event source with schedule.fired ([#2608](https://github.com/gritzapp/gritz/issues/2608)) ([1371ebc](https://github.com/gritzapp/gritz/commit/1371ebc50dd7bd13faadfb3ce5e76e9838e78990))
* expire task tokens after 8 hours ([#2679](https://github.com/gritzapp/gritz/issues/2679)) ([a8d4320](https://github.com/gritzapp/gritz/commit/a8d43204cc4a039156ca753d52f99addb364d87e))
* fire a schedule now with FireSchedule and fire_schedule ([#2614](https://github.com/gritzapp/gritz/issues/2614)) ([0dedece](https://github.com/gritzapp/gritz/commit/0dedece0316626c84cb496916779aca423bd532e))
* **gritzclient:** send Gritz-Compat and a gritz User-Agent ([#2813](https://github.com/gritzapp/gritz/issues/2813)) ([944d5c2](https://github.com/gritzapp/gritz/commit/944d5c2de20ee92f13d65012c7e88c056df697d4))
* identify task callers and record them as task actors ([#2677](https://github.com/gritzapp/gritz/issues/2677)) ([9f6a9c6](https://github.com/gritzapp/gritz/commit/9f6a9c6272b7db1617d2fb1823b13826a36766e5))
* **jobqueue:** add a delivery job that writes one entry to one task ([#2788](https://github.com/gritzapp/gritz/issues/2788)) ([fecc2e7](https://github.com/gritzapp/gritz/commit/fecc2e70b1fa638a7a2dd78ac2ce2994c7ebe536))
* **jobqueue:** add OpenTelemetry instrumentation for River ([#2717](https://github.com/gritzapp/gritz/issues/2717)) ([bc74731](https://github.com/gritzapp/gritz/commit/bc74731f4d8f73104cbb4b07dbccf7c905f087a9))
* **pubsub:** add LocalPubSub.CloseAll and end SSE streams on close ([#2723](https://github.com/gritzapp/gritz/issues/2723)) ([b2d5870](https://github.com/gritzapp/gritz/commit/b2d5870a75d50d0e120611e1bd9c80ada40e43ec))
* **pubsub:** add PostgresPubSub ([#2727](https://github.com/gritzapp/gritz/issues/2727)) ([22ad1b8](https://github.com/gritzapp/gritz/commit/22ad1b87f3303ada3a48d0d8f4fce75bac948509))
* **pubsub:** deliver notifications over Postgres LISTEN/NOTIFY ([#2728](https://github.com/gritzapp/gritz/issues/2728)) ([3dedd74](https://github.com/gritzapp/gritz/commit/3dedd743fddf0c9138e2ba3dd6deeb831c966b79))
* remove the get_my_task agent tool ([#2655](https://github.com/gritzapp/gritz/issues/2655)) ([cfbe310](https://github.com/gritzapp/gritz/commit/cfbe3102dcd1bbf04e4833d3e8400b9d9c6ac8b4))
* render messages in the task timeline and filter them in gritz mcp ([#2681](https://github.com/gritzapp/gritz/issues/2681)) ([044ab4e](https://github.com/gritzapp/gritz/commit/044ab4e1b64d4cd0e14a66fd810c6c7325362e52))
* **runner:** fail a run whose sandbox driver is too old ([#2816](https://github.com/gritzapp/gritz/issues/2816)) ([29d4e70](https://github.com/gritzapp/gritz/commit/29d4e704eb7e78c7d1d3c672726ce0fc6b91554f))
* **scheduler:** enqueue schedule.fired events instead of routing them in the tick ([#2637](https://github.com/gritzapp/gritz/issues/2637)) ([778ea8d](https://github.com/gritzapp/gritz/commit/778ea8dd1ba69af4db411c644b355905c6fdc34d))
* **scheduler:** route schedule.fired through the agent's triggers ([#2612](https://github.com/gritzapp/gritz/issues/2612)) ([caa7d19](https://github.com/gritzapp/gritz/commit/caa7d195249eca31f2a7feb504f4504a68bf4e75))
* send CreateTask and UpdateTask text as user messages ([#2686](https://github.com/gritzapp/gritz/issues/2686)) ([05ba0c1](https://github.com/gritzapp/gritz/commit/05ba0c16244a0d1943f03f7a0da66ba0a39f04f0))
* **server:** reject outdated clients by their Gritz-Compat header ([#2812](https://github.com/gritzapp/gritz/issues/2812)) ([2a6fb84](https://github.com/gritzapp/gritz/commit/2a6fb84530ffd6dea1d6ccc2a6d4b60b3d8027d9))
* **server:** wire the server with fx ([#2651](https://github.com/gritzapp/gritz/issues/2651)) ([178f931](https://github.com/gritzapp/gritz/commit/178f931157c17ef550e71c075bebcf92189bbd0d)), refs [#2649](https://github.com/gritzapp/gritz/issues/2649)
* **server:** wire the server's River client ([#2631](https://github.com/gritzapp/gritz/issues/2631)) ([edcf5f6](https://github.com/gritzapp/gritz/commit/edcf5f6a90d7f24abf5e6f8e47696aec9e1eedb2))
* **store:** add a2a_tasks table, model.A2ATask and its store methods ([#2749](https://github.com/gritzapp/gritz/issues/2749)) ([90a3593](https://github.com/gritzapp/gritz/commit/90a35932b4acb79e63977bb526daaed89cf8e30e))
* **store:** add task_links.disabled_at and DisableLinks ([#2662](https://github.com/gritzapp/gritz/issues/2662)) ([56f2021](https://github.com/gritzapp/gritz/commit/56f202123c8ac4f8b37f79cf59d190604425b731))
* **store:** run River's migrator after the dbmate migrations ([#2630](https://github.com/gritzapp/gritz/issues/2630)) ([46f39f0](https://github.com/gritzapp/gritz/commit/46f39f071759ea9889898eb2c2b85bca770f7db4))
* **webui:** add A2A task list and detail pages ([#2766](https://github.com/gritzapp/gritz/issues/2766)) ([5a5044c](https://github.com/gritzapp/gritz/commit/5a5044ca86749c567c6c9c25670346242cdb3ca6))
* **webui:** add an A2A switch and agent card URL to the agent page ([#2769](https://github.com/gritzapp/gritz/issues/2769)) ([7d17c86](https://github.com/gritzapp/gritz/commit/7d17c86d2e8df3256b6c3d4918b4fd9e5b443358))
* **webui:** add Clone to the agents list row menu ([#2668](https://github.com/gritzapp/gritz/issues/2668)) ([aa3ab30](https://github.com/gritzapp/gritz/commit/aa3ab302e1d62030379b59e8b4d062dd18d39ca3))
* **webui:** autolink list in the link kind editor ([#2747](https://github.com/gritzapp/gritz/issues/2747)) ([eeb91db](https://github.com/gritzapp/gritz/commit/eeb91db882cab853fb294ec314f39fa130fc232c))
* **webui:** edit an agent's call list and show who sent an A2A task ([#2798](https://github.com/gritzapp/gritz/issues/2798)) ([6132f36](https://github.com/gritzapp/gritz/commit/6132f364d33c66ec3b09688682056664a6754513))
* **webui:** open the tasks a schedule fire reached ([#2619](https://github.com/gritzapp/gritz/issues/2619)) ([667fae2](https://github.com/gritzapp/gritz/commit/667fae21c7cc2a463440e70ddfb8b99e05beb9a8))
* **webui:** schedules section, schedule triggers and fire now ([#2615](https://github.com/gritzapp/gritz/issues/2615)) ([e9bc444](https://github.com/gritzapp/gritz/commit/e9bc4444aef621a30aa5b5944199a062006985f9))
* **webui:** show A2A on the gritz task page ([#2770](https://github.com/gritzapp/gritz/issues/2770)) ([10def26](https://github.com/gritzapp/gritz/commit/10def269e6fd4bf724b0d66d0920bae3da191588))
* **webui:** show an A2A call as one conversation on both task pages ([#2802](https://github.com/gritzapp/gritz/issues/2802)) ([0dfd25c](https://github.com/gritzapp/gritz/commit/0dfd25c9e1a07c9c89520b066e542230b402aaa0))
* **webui:** show disabled links in the task page and get_task ([#2665](https://github.com/gritzapp/gritz/issues/2665)) ([7012021](https://github.com/gritzapp/gritz/commit/701202135682cd2df21fe1ec71161971797a36f6))
* **webui:** show switcher tasks like the task list ([#2620](https://github.com/gritzapp/gritz/issues/2620)) ([dcd1bde](https://github.com/gritzapp/gritz/commit/dcd1bde25bdc2ce7a93ca5ff1409226244d4a387))
* write the router's prompts as router messages ([#2685](https://github.com/gritzapp/gritz/issues/2685)) ([8470f16](https://github.com/gritzapp/gritz/commit/8470f16e73a436306786c7198e3eb0432b6f5d37))


### Bug Fixes

* **agent:** restore the gritzrpc v1 wire format of v5.10.0 ([#2833](https://github.com/gritzapp/gritz/issues/2833)) ([d68eae5](https://github.com/gritzapp/gritz/commit/d68eae5682a980224da5ab52afc7babec1c6b375))
* **apiserver:** return FailedPrecondition for rejected task transitions ([#2569](https://github.com/gritzapp/gritz/issues/2569)) ([3e10246](https://github.com/gritzapp/gritz/commit/3e10246b96ba35f7c83395884d7ba6a1501d1131))
* describe an unnamed schedule's event as "Schedule fired" ([#2617](https://github.com/gritzapp/gritz/issues/2617)) ([b9d3f9d](https://github.com/gritzapp/gritz/commit/b9d3f9d545486dfa70bce05d84856e9c3112af75))
* **eventqueue:** route events only in InputEvent.Orgs ([#2643](https://github.com/gritzapp/gritz/issues/2643)) ([0754c18](https://github.com/gritzapp/gritz/commit/0754c18df3bdebd55766d621f84edf7e4b3f5fa7))
* **lambdamicrovm:** bound each control-plane call with a timeout ([#2794](https://github.com/gritzapp/gritz/issues/2794)) ([079d083](https://github.com/gritzapp/gritz/commit/079d08341f756ee5123aef032965ca44b1ebbb9a))
* return created_at from AddOrgMember and restore proto enum casts ([#2584](https://github.com/gritzapp/gritz/issues/2584)) ([0e78d42](https://github.com/gritzapp/gritz/commit/0e78d42b681157e5a4c2b0cbd3fc9d3511b26983))
* **runner:** report why the driver proxy could not reach the driver ([#2471](https://github.com/gritzapp/gritz/issues/2471)) ([35a8521](https://github.com/gritzapp/gritz/commit/35a8521073f1658a98b33f1777ab3c933e84d57b)), refs [#2470](https://github.com/gritzapp/gritz/issues/2470)
* **server:** drop redundant UPDATED lifecycle entry on message wake ([#2692](https://github.com/gritzapp/gritz/issues/2692)) ([c8f2edd](https://github.com/gritzapp/gritz/commit/c8f2eddc033e82c0c30cdd5f16f4449bd5bb8b15))
* **shell:** clean up shell sessions when the server stops ([#2726](https://github.com/gritzapp/gritz/issues/2726)) ([084866b](https://github.com/gritzapp/gritz/commit/084866bcdd932a0f798eaa5daa28e09ae0eb4648))
* **taskservice:** write lifecycle events before task hooks run ([#2762](https://github.com/gritzapp/gritz/issues/2762)) ([f4bb88f](https://github.com/gritzapp/gritz/commit/f4bb88f0f7bb2c5e87b67a5ea242c01039d1e4bc))
* **webui:** discard on the new agent page returns to the agent list ([#2669](https://github.com/gritzapp/gritz/issues/2669)) ([55dfa46](https://github.com/gritzapp/gritz/commit/55dfa462a2436fc87bf9908b6acb8dc9f50ff687))


### Miscellaneous

* **a2a:** inline lockCaller ([#2801](https://github.com/gritzapp/gritz/issues/2801)) ([d95f97c](https://github.com/gritzapp/gritz/commit/d95f97c6b4f310c609fe221218869040713a9bd3))
* **a2a:** inline tellCaller and failed ([#2800](https://github.com/gritzapp/gritz/issues/2800)) ([60a90c6](https://github.com/gritzapp/gritz/commit/60a90c686bf5b43bec5e2efa267351ef8aea5056))
* **a2a:** leave the context ID out of message details ([#2847](https://github.com/gritzapp/gritz/issues/2847)) ([40fb234](https://github.com/gritzapp/gritz/commit/40fb23495d31845944308607ddee8a2d4213ba51))
* **a2a:** name the two sides of a call by agent ID and task ID ([#2799](https://github.com/gritzapp/gritz/issues/2799)) ([2bcd18f](https://github.com/gritzapp/gritz/commit/2bcd18f4c60fdfdf607cca1aa3945e7dfb7f853a))
* **a2a:** read a call's a2atask in its transaction ([#2804](https://github.com/gritzapp/gritz/issues/2804)) ([312aa4c](https://github.com/gritzapp/gritz/commit/312aa4ca93d528551bb446f6238cf6ef84ffd7c7))
* add a mise task for cutting a beta release ([6aad69f](https://github.com/gritzapp/gritz/commit/6aad69f06db8c886056d95c5d6dab315cfeb5026))
* add a v5 to v6 migration guide ([#2837](https://github.com/gritzapp/gritz/issues/2837)) ([1a2a886](https://github.com/gritzapp/gritz/commit/1a2a88601cb508368988c7cecac204578f89002c))
* add dokku healthcheck app.json to server image ([#2736](https://github.com/gritzapp/gritz/issues/2736)) ([48fee41](https://github.com/gritzapp/gritz/commit/48fee41878004b00ecca3d45cdd7d762018bbf1e))
* add manually dispatched beta releases ([6206156](https://github.com/gritzapp/gritz/commit/6206156d4d79b2204994c856ca2bb16821e9f57b))
* add taskservice with Create, for the API ([#2566](https://github.com/gritzapp/gritz/issues/2566)) ([4013ba4](https://github.com/gritzapp/gritz/commit/4013ba45b6a3f0d3f8718fded662bbee423091e5))
* **agent:** add gritzrpcv2 wire types and gritzrpcconv mapping ([#2831](https://github.com/gritzapp/gritz/issues/2831)) ([c188535](https://github.com/gritzapp/gritz/commit/c188535f8fe4f9cb296b201ab2682779ed6660b5))
* **agent:** move the gritzrpc process code into gritzrpc ([#2830](https://github.com/gritzapp/gritz/issues/2830)) ([6452d69](https://github.com/gritzapp/gritz/commit/6452d6900d3bb215f87af5ace0b058a0d95d6b70))
* **archiver:** auto-archive through taskservice ([#2579](https://github.com/gritzapp/gritz/issues/2579)) ([bed237b](https://github.com/gritzapp/gritz/commit/bed237b904ba40708a9d27071a361bdde107ecdf))
* **archiver:** drive the archive tick from a River periodic job ([#2701](https://github.com/gritzapp/gritz/issues/2701)) ([a3fcc61](https://github.com/gritzapp/gritz/commit/a3fcc6172424a768fa3ec0ecb3fddaa0920849ae))
* catch up on changes since [#2551](https://github.com/gritzapp/gritz/issues/2551) ([#2715](https://github.com/gritzapp/gritz/issues/2715)) ([7b3b956](https://github.com/gritzapp/gritz/commit/7b3b9568b3016cc56f652b60f9e4aba723fe859c))
* **deps:** move to zitadel-go v4 fork ([#2710](https://github.com/gritzapp/gritz/issues/2710)) ([90ef49a](https://github.com/gritzapp/gritz/commit/90ef49adf4580ca5e2c0f58f7c8a68ed424cd9ef))
* describe A2A as an agent setting with its web UI pages ([#2772](https://github.com/gritzapp/gritz/issues/2772)) ([b5c3344](https://github.com/gritzapp/gritz/commit/b5c3344b817f72b2d44c56f179d0627fc468113f))
* describe gritzrpc v2 and the workspace's gritzrpc.protocol ([#2835](https://github.com/gritzapp/gritz/issues/2835)) ([012192e](https://github.com/gritzapp/gritz/commit/012192ebab2ebc0e6fccdb05d0c9b36876530b35))
* describe outdated clients and too-old sandbox drivers ([#2819](https://github.com/gritzapp/gritz/issues/2819)) ([7178dac](https://github.com/gritzapp/gritz/commit/7178dac60f1ec1b8e694fe6bc20e4ff6e38610ea))
* describe sending A2A work to a task by its context ID ([#2851](https://github.com/gritzapp/gritz/issues/2851)) ([839100b](https://github.com/gritzapp/gritz/commit/839100b9dc7e08415dd7855529d246375b1b0489))
* **dev:** add A2A workspaces to the dev stack ([e2e127b](https://github.com/gritzapp/gritz/commit/e2e127bbc6b1cafcd804f1a099730fe02081f26e))
* document agents calling agents over A2A ([#2803](https://github.com/gritzapp/gritz/issues/2803)) ([db72bb0](https://github.com/gritzapp/gritz/commit/db72bb0e345e9ef228ab17cefab943b9d163f6be))
* document link kind autolinks ([#2748](https://github.com/gritzapp/gritz/issues/2748)) ([f689a79](https://github.com/gritzapp/gritz/commit/f689a798123da0f45f9f12142bbf1f13df0818ff))
* document the experimental A2A server ([#2755](https://github.com/gritzapp/gritz/issues/2755)) ([308fb4f](https://github.com/gritzapp/gritz/commit/308fb4fa1c29766334fe6d7b942e08bbcf6988f2))
* **e2e:** drain route jobs through River's JobList ([#2703](https://github.com/gritzapp/gritz/issues/2703)) ([160d9c0](https://github.com/gritzapp/gritz/commit/160d9c025b9fdb809e308293f75f5abc6aae5259))
* **eventqueue:** route one event per job ([#2639](https://github.com/gritzapp/gritz/issues/2639)) ([29af16f](https://github.com/gritzapp/gritz/commit/29af16f285d752fa5387c6030ac73bf82b8eaeba))
* **eventqueue:** take the org as an argument and the key from the event ([#2645](https://github.com/gritzapp/gritz/issues/2645)) ([fdb7c16](https://github.com/gritzapp/gritz/commit/fdb7c16e6c9fb6776af8112ffe6fe5a98aa0095f)), refs [#2644](https://github.com/gritzapp/gritz/issues/2644)
* **eventrouter:** add Trigger type with Admits, Match and YieldedTo ([#2578](https://github.com/gritzapp/gritz/issues/2578)) ([60cf335](https://github.com/gritzapp/gritz/commit/60cf335e900e082c18d50467a7d509bb3c96437b))
* **eventrouter:** apply a plan in the caller's transaction ([#2607](https://github.com/gritzapp/gritz/issues/2607)) ([13e9a76](https://github.com/gritzapp/gritz/commit/13e9a76a8ba00019c2ca6c90ba1a9bbe94116581))
* **eventrouter:** inline Router.attach ([#2576](https://github.com/gritzapp/gritz/issues/2576)) ([690e2b4](https://github.com/gritzapp/gritz/commit/690e2b403859dcd43cecdc61222d367b9734ca2e))
* **eventrouter:** route deliveries and creations through taskservice ([#2571](https://github.com/gritzapp/gritz/issues/2571)) ([c34e4be](https://github.com/gritzapp/gritz/commit/c34e4bee3f934c93bc3384c4653df7ace8e08d3e))
* **eventrouter:** route each org in the caller's transaction under a resource lock ([#2632](https://github.com/gritzapp/gritz/issues/2632)) ([1924390](https://github.com/gritzapp/gritz/commit/19243902b40250c15a53ff8b30237e5532f0410e))
* **eventrouter:** split Apply into Apply and ApplyTx ([#2609](https://github.com/gritzapp/gritz/issues/2609)) ([5d62dd5](https://github.com/gritzapp/gritz/commit/5d62dd5d825dcb7fb5ef028ddc36165e67cb40ef))
* **jobqueue:** add testjobqueue package ([#2705](https://github.com/gritzapp/gritz/issues/2705)) ([5e2ecf3](https://github.com/gritzapp/gritz/commit/5e2ecf36753cbed7ad1189f9e3f01dced2659312))
* **jobqueue:** make queue names variables tests can set ([#2700](https://github.com/gritzapp/gritz/issues/2700)) ([ec6bc7c](https://github.com/gritzapp/gritz/commit/ec6bc7c126d6d92199db5aa0d27892f7db227dba))
* **jobqueue:** merge the jobs and eventqueue packages into jobqueue ([#2647](https://github.com/gritzapp/gritz/issues/2647)) ([ce33bf2](https://github.com/gritzapp/gritz/commit/ce33bf26165a6cc205d4268c89ff367d37eefe48))
* **jobqueue:** return an iterator from UnfinishedJobs ([#2704](https://github.com/gritzapp/gritz/issues/2704)) ([39c785e](https://github.com/gritzapp/gritz/commit/39c785e5afe8e1c9ee2e32be2e4d10318ef2d748))
* make docs updates the last step of a piece of work ([db63813](https://github.com/gritzapp/gritz/commit/db63813f26e0e9a7bba109ff2997d2504d567706))
* mark generated files in .gitattributes ([33d8f91](https://github.com/gritzapp/gritz/commit/33d8f91f42957fe46087f49604e9a73f4807fca8))
* move first matching trigger onto Agent ([#2590](https://github.com/gritzapp/gritz/issues/2590)) ([deae7f9](https://github.com/gritzapp/gritz/commit/deae7f99214e9dc95352d1cc2f3b6d8d31728b1c))
* move link kind admission onto AgentLinkEvent ([#2589](https://github.com/gritzapp/gritz/issues/2589)) ([40905af](https://github.com/gritzapp/gritz/commit/40905af12b6d12aafcfe88ce268395c36be3a45c))
* move model proto conversions into protoconv ([#2582](https://github.com/gritzapp/gritz/issues/2582)) ([c444024](https://github.com/gritzapp/gritz/commit/c444024185f57bea198f2e1481c37fc268b771af))
* move router matching rules onto model types ([#2588](https://github.com/gritzapp/gritz/issues/2588)) ([3ffe904](https://github.com/gritzapp/gritz/commit/3ffe9045e623884c17aa35b7c4b6df9a66c0ebdd))
* move trigger link construction onto AgentLink ([#2591](https://github.com/gritzapp/gritz/issues/2591)) ([a3ce6d6](https://github.com/gritzapp/gritz/commit/a3ce6d601c10c3a7d10bdd5e7e5b06297f77983f))
* move user task transitions into taskservice ([#2568](https://github.com/gritzapp/gritz/issues/2568)) ([f9af129](https://github.com/gritzapp/gritz/commit/f9af129a4934f158d1e788a3960f7785c1996332))
* **pagerdutyserver:** default logger with cmp.Or ([#2556](https://github.com/gritzapp/gritz/issues/2556)) ([01352ad](https://github.com/gritzapp/gritz/commit/01352ad53c310f1c86c46e901446170759035ce6))
* remove TestEvent created_event_id ([#2574](https://github.com/gritzapp/gritz/issues/2574)) ([480416b](https://github.com/gritzapp/gritz/commit/480416bc66e948e69c68fb95e6b8be0e54547b55)), refs [#2573](https://github.com/gritzapp/gritz/issues/2573)
* remove the deprecated instruction and report event arms ([#2690](https://github.com/gritzapp/gritz/issues/2690)) ([39c1d3e](https://github.com/gritzapp/gritz/commit/39c1d3e0a7189af3923105508d7ed7999d12d17d))
* rename the schedule.fired schedule attr to name ([#2618](https://github.com/gritzapp/gritz/issues/2618)) ([6d414df](https://github.com/gritzapp/gritz/commit/6d414df735b17d0120202526e65e8f16b112a98e))
* **runner:** return a lost driver as an error ([#2818](https://github.com/gritzapp/gritz/issues/2818)) ([2d46cae](https://github.com/gritzapp/gritz/commit/2d46caeeecad5755a88b71407de9dd9b38befa88))
* **scheduler:** create scheduled tasks through taskservice ([#2570](https://github.com/gritzapp/gritz/issues/2570)) ([a857a73](https://github.com/gritzapp/gritz/commit/a857a73a33857b3befafd4244eba1741e4bf14f8))
* **scheduler:** drive the schedule tick from a River periodic job ([#2699](https://github.com/gritzapp/gritz/issues/2699)) ([c523739](https://github.com/gritzapp/gritz/commit/c523739a9b0faa306df332012c2d5b52b184b977))
* **scheduler:** range over notifications by value ([#2554](https://github.com/gritzapp/gritz/issues/2554)) ([0854ad7](https://github.com/gritzapp/gritz/commit/0854ad71160b5199ba754f14ac7b0b5b322343e5))
* **server:** extract an agentservice package ([#2745](https://github.com/gritzapp/gritz/issues/2745)) ([2bdbd9b](https://github.com/gritzapp/gritz/commit/2bdbd9b918b0a822fceabac84b431ae6f377e0b4))
* share a ForkLock-holding testx.WriteExecutable helper ([#2702](https://github.com/gritzapp/gritz/issues/2702)) ([a4bb791](https://github.com/gritzapp/gritz/commit/a4bb7919f948abc8808129bc45cf134c73c2f19e))
* **skills:** add gritz-prototype skill ([ba75928](https://github.com/gritzapp/gritz/commit/ba75928e0f944d33bdfcdc37c8351631a9b19b16))
* **skills:** give tasks problems instead of solutions in gritz-orchestrator ([bbbf0ea](https://github.com/gritzapp/gritz/commit/bbbf0ead70c03e99d57c6f205515739f92b5ce18))
* skip checks on draft PRs ([#2613](https://github.com/gritzapp/gritz/issues/2613)) ([2c1f14b](https://github.com/gritzapp/gritz/commit/2c1f14be91c301f894d10e31fff28ec7f4099479))
* **store:** use pgtype for nullable columns ([#2605](https://github.com/gritzapp/gritz/issues/2605)) ([02edbeb](https://github.com/gritzapp/gritz/commit/02edbebaab716e4cff65f170994fde90965fcbb2))
* **store:** use pgx v5 natively instead of database/sql ([#2604](https://github.com/gritzapp/gritz/issues/2604)) ([eca6b56](https://github.com/gritzapp/gritz/commit/eca6b5619bf5b0e0c883d14b235647a863cb246f))
* **taskservice:** add InTxValue ([#2575](https://github.com/gritzapp/gritz/issues/2575)) ([ef71e9c](https://github.com/gritzapp/gritz/commit/ef71e9c59910a0eb230f98974b976bb221f21baf))
* **taskservice:** move runner events and shell into taskservice ([#2577](https://github.com/gritzapp/gritz/issues/2577)) ([fb075b8](https://github.com/gritzapp/gritz/commit/fb075b840b517f1044056ecac9f805b67cff65b1))
* use cmp.Or for zero-value defaults ([#2557](https://github.com/gritzapp/gritz/issues/2557)) ([fe0ec81](https://github.com/gritzapp/gritz/commit/fe0ec814bb50be40c2f874520a62543e29eb3536))
* version betas with git-cliff in the local release:beta task ([7491e8e](https://github.com/gritzapp/gritz/commit/7491e8e411a0975a70825dbf5c748a6504658602))

## [5.10.0](https://github.com/gritzapp/gritz/compare/v5.9.0...v5.10.0) (2026-12-03)


### Features

* **atlassian:** add priority and reporter attrs to Jira issue events ([#2550](https://github.com/gritzapp/gritz/issues/2550)) ([a412861](https://github.com/gritzapp/gritz/commit/a41286199f2b2a0f5d5da6b3f379cb2613b4e291))
* **atlassian:** parse Jira issue priority and reporter ([#2545](https://github.com/gritzapp/gritz/issues/2545)) ([8f24d1b](https://github.com/gritzapp/gritz/commit/8f24d1ba4367df9c111bb1021ff78a2e113595d3))


### Miscellaneous

* document Jira priority and reporter attributes ([#2551](https://github.com/gritzapp/gritz/issues/2551)) ([d86e7c3](https://github.com/gritzapp/gritz/commit/d86e7c3c467a4161b7fadd93e8ef6c049bec25d2))

## [5.9.0](https://github.com/gritzapp/gritz/compare/v5.8.0...v5.9.0) (2026-12-01)


### Features

* add PagerDuty webhook RPCs ([#2530](https://github.com/gritzapp/gritz/issues/2530)) ([b357062](https://github.com/gritzapp/gritz/commit/b35706265b7cce2365565a0ca7a95ecf0c208e57))
* add pagerduty_webhooks table and store queries ([#2523](https://github.com/gritzapp/gritz/issues/2523)) ([cd18ce7](https://github.com/gritzapp/gritz/commit/cd18ce71a890a0b54920e11c0c5dfac2f980f630))
* add x/pagerduty webhook parsing and verification ([#2520](https://github.com/gritzapp/gritz/issues/2520)) ([ccac917](https://github.com/gritzapp/gritz/commit/ccac91774d81734945b080057a438967fb06e91f))
* declare enum values on event attributes ([#2493](https://github.com/gritzapp/gritz/issues/2493)) ([fa9931a](https://github.com/gritzapp/gritz/commit/fa9931a1c6c900580b48c9fe00e440f6726e9aeb))
* let an event type's schema require public ([#2492](https://github.com/gritzapp/gritz/issues/2492)) ([b8dab1d](https://github.com/gritzapp/gritz/commit/b8dab1dd28c00e3435db8bf25761ed16ed0357dd))
* receive PagerDuty webhooks ([#2529](https://github.com/gritzapp/gritz/issues/2529)) ([f88a2a3](https://github.com/gritzapp/gritz/commit/f88a2a3c9a38df85d5d699c57889713fcae12a88))
* register PagerDuty event and link types ([#2522](https://github.com/gritzapp/gritz/issues/2522)) ([f405836](https://github.com/gritzapp/gritz/commit/f405836788cb8f1204820e7bd6a4d42ec550b410))
* require public on GitHub check-run event types ([#2496](https://github.com/gritzapp/gritz/issues/2496)) ([4fdbf65](https://github.com/gritzapp/gritz/commit/4fdbf65b204b0fe63908f3aa6ec344d5c4eead34))
* **runner:** accept a mapping form for workspace setup commands ([#2506](https://github.com/gritzapp/gritz/issues/2506)) ([44fcf0f](https://github.com/gritzapp/gritz/commit/44fcf0f3d22f38297a918e8a56b830d56bb913ed))
* **runner:** add the OpenCode agent ([#2528](https://github.com/gritzapp/gritz/issues/2528)) ([1b2e8d2](https://github.com/gritzapp/gritz/commit/1b2e8d203310b6d458dc9d45737bd6447643e25e))
* **runner:** configure the OpenCode agent from workspaces.yaml ([#2531](https://github.com/gritzapp/gritz/issues/2531)) ([317071e](https://github.com/gritzapp/gritz/commit/317071ebbe93d05729d2637421c8a4096fbcc9e5))
* **runner:** retry failed setup commands in the driver ([#2507](https://github.com/gritzapp/gritz/issues/2507)) ([152e082](https://github.com/gritzapp/gritz/commit/152e082b3e62699206f2f3a9b95c4b92b0ef3d0c))
* **webui:** add PagerDuty settings and event rendering ([#2532](https://github.com/gritzapp/gritz/issues/2532)) ([c67b873](https://github.com/gritzapp/gritz/commit/c67b8730519be11c4f6b6a48cb89ec9e7a64aff2))


### Bug Fixes

* **github:** match mentions GitHub links and lowercase them ([#2498](https://github.com/gritzapp/gritz/issues/2498)) ([d3cc339](https://github.com/gritzapp/gritz/commit/d3cc3390904dc0f278ceb21a404b9b3c3ab13384)), closes [#2497](https://github.com/gritzapp/gritz/issues/2497)
* **webui:** show the new task's agent in the sidebar header ([#2489](https://github.com/gritzapp/gritz/issues/2489)) ([149d1dd](https://github.com/gritzapp/gritz/commit/149d1ddde459b51138cfa6cc339dca40a6ac5e7e))


### Miscellaneous

* document retries for workspace setup commands ([#2508](https://github.com/gritzapp/gritz/issues/2508)) ([547685d](https://github.com/gritzapp/gritz/commit/547685d5fa9aa1938720cf2a0d9e817c7df0bfd9))
* document the PagerDuty integration ([#2533](https://github.com/gritzapp/gritz/issues/2533)) ([7ea24e7](https://github.com/gritzapp/gritz/commit/7ea24e77ca604e8deab164fb56845e6e046f27b8))
* document the pull_request_push GitHub event ([#2485](https://github.com/gritzapp/gritz/issues/2485)) ([5929fa5](https://github.com/gritzapp/gritz/commit/5929fa55ee7e258872ee7264d45261e31e0c5e0f))
* note that GitHub mention values are lowercased ([#2499](https://github.com/gritzapp/gritz/issues/2499)) ([e85fa09](https://github.com/gritzapp/gritz/commit/e85fa09a63fc01764958732a26d7686ac5f3688e))
* require public on GitHub check-run event types ([#2500](https://github.com/gritzapp/gritz/issues/2500)) ([9bfa2c5](https://github.com/gritzapp/gritz/commit/9bfa2c5f475e1c95868655de054857d31606b486))
* require public on link kind event types for custom events ([#2494](https://github.com/gritzapp/gritz/issues/2494)) ([920d1aa](https://github.com/gritzapp/gritz/commit/920d1aac7a875c743e27339b5cfc68ca2370aefc))

## [5.8.0](https://github.com/gritzapp/gritz/compare/v5.7.0...v5.8.0) (2026-11-30)


### Features

* **github:** add a pull_request_push event for commits pushed to a PR ([#2483](https://github.com/gritzapp/gritz/issues/2483)) ([bb2df6a](https://github.com/gritzapp/gritz/commit/bb2df6a9d37b38a7707b26c75efb5602b2541c2c))

## [5.7.0](https://github.com/gritzapp/gritz/compare/v5.6.0...v5.7.0) (2026-11-30)


### Features

* **github:** add a repo attribute to every GitHub event type ([#2478](https://github.com/gritzapp/gritz/issues/2478)) ([9a5ff88](https://github.com/gritzapp/gritz/commit/9a5ff88f85f01f4b1cddec769b2c63f71d2e1d19))


### Bug Fixes

* **webui:** show an attribute by its key when it has no label ([#2481](https://github.com/gritzapp/gritz/issues/2481)) ([1df0d63](https://github.com/gritzapp/gritz/commit/1df0d6395622f2c75dcdf8675453ab30c6180fe7))
* **webui:** skip field help icons when tabbing through inputs ([#2482](https://github.com/gritzapp/gritz/issues/2482)) ([436bbf4](https://github.com/gritzapp/gritz/commit/436bbf467642096304b668b2ae8ffe7196bdfaad)), closes [#2473](https://github.com/gritzapp/gritz/issues/2473)


### Miscellaneous

* document the repo attribute on every GitHub event type ([#2480](https://github.com/gritzapp/gritz/issues/2480)) ([9eb4a3a](https://github.com/gritzapp/gritz/commit/9eb4a3afa23dd9d50bbdd0d19878e0774d862fc9))

## [5.6.0](https://github.com/gritzapp/gritz/compare/v5.5.0...v5.6.0) (2026-11-29)


### Features

* **webui:** create a link kind from a trigger's link select ([dd7427a](https://github.com/gritzapp/gritz/commit/dd7427a39278167295c4cac31137b00852e36b25))


### Bug Fixes

* **webui:** clear a trigger's link when its link kind is removed ([db7a6de](https://github.com/gritzapp/gritz/commit/db7a6de9a966c70c23aa010a830efbceee6c4824))


### Miscellaneous

* describe an agent's monogram colour and emoji ([#2467](https://github.com/gritzapp/gritz/issues/2467)) ([0b04eda](https://github.com/gritzapp/gritz/commit/0b04edaf917305af7f7e43b5023febcb093743f3))

## [5.5.0](https://github.com/gritzapp/gritz/compare/v5.4.0...v5.5.0) (2026-11-28)


### Features

* customise an agent's monogram colour and emoji ([#2466](https://github.com/gritzapp/gritz/issues/2466)) ([5c85abc](https://github.com/gritzapp/gritz/commit/5c85abc431ea2a4ec78275dd8c2241a99e5b3a05))
* **webui:** make the whole agents list row open the agent ([d234ed5](https://github.com/gritzapp/gritz/commit/d234ed5d7e39898eacc1acbb046cfe94607de9c2))
* **webui:** make the whole task row open the task ([9774bdd](https://github.com/gritzapp/gritz/commit/9774bdd3b261deec24d2e16bae217e4a15bdbb26))
* **webui:** merge the task list's agent and task columns ([372bdb3](https://github.com/gritzapp/gritz/commit/372bdb30f784302a6b3480e7b0aa44ce4806b1f4))
* **webui:** move the task's agent into the sidebar's top bar ([1b79597](https://github.com/gritzapp/gritz/commit/1b7959745c3f5f815f7166360eaa9608b6c6747a))
* **webui:** show the task id in place of "Unnamed" ([93c3c6a](https://github.com/gritzapp/gritz/commit/93c3c6a41d23ffa8222b0096626cc9434d49c88b))


### Bug Fixes

* **webui:** hide the agents list's Starts on column on narrow screens ([b4a5a48](https://github.com/gritzapp/gritz/commit/b4a5a482d3dd823bc42d98ba00fdaaad8f11ef42))


### Miscellaneous

* catch up with v5.3.0 and v5.4.0 ([#2462](https://github.com/gritzapp/gritz/issues/2462)) ([d0be59f](https://github.com/gritzapp/gritz/commit/d0be59f210ccdcbb2de680607c426e6974130a71))
* describe the task list's merged Task column ([#2464](https://github.com/gritzapp/gritz/issues/2464)) ([42e52ae](https://github.com/gritzapp/gritz/commit/42e52aea882d65ced106f369090b6bc294ef1715))
* the whole agents list row opens the agent ([#2465](https://github.com/gritzapp/gritz/issues/2465)) ([dfff98f](https://github.com/gritzapp/gritz/commit/dfff98f97919f67939a83e84457f92886c8f9fd2))

## [5.4.0](https://github.com/gritzapp/gritz/compare/v5.3.0...v5.4.0) (2026-11-27)


### Features

* add a description field to agent link kinds ([#2455](https://github.com/gritzapp/gritz/issues/2455)) ([3c07cdb](https://github.com/gritzapp/gritz/commit/3c07cdb72a17136f1b80cfd365e2d9e855ab1e48))
* add a negate field to conditions ([#2456](https://github.com/gritzapp/gritz/issues/2456)) ([713fa5e](https://github.com/gritzapp/gritz/commit/713fa5e2e9e692f051a8f69d007ad3e8ad3b46a5))
* add issue_opened and issue_closed GitHub event types ([#2458](https://github.com/gritzapp/gritz/issues/2458)) ([6901810](https://github.com/gritzapp/gritz/commit/6901810950c6f597efacd43714534cfb0e3a324a))
* add issue_status_changed Jira event type ([#2457](https://github.com/gritzapp/gritz/issues/2457)) ([aaa462a](https://github.com/gritzapp/gritz/commit/aaa462aff89ef8105af1986f2c4b113683e2acb8))
* add pull_request_review_requested GitHub event type ([#2453](https://github.com/gritzapp/gritz/issues/2453)) ([6c9db91](https://github.com/gritzapp/gritz/commit/6c9db91460e75f4ff8b7edb0fe8299c08ac2af1b))
* **webui:** add a Clone action to the agent page ([#2461](https://github.com/gritzapp/gritz/issues/2461)) ([d3ccff6](https://github.com/gritzapp/gritz/commit/d3ccff6366ae7d2e0dc1628b717a7f319da0cf19))
* **webui:** move the agent to the first column of the task list ([03a5230](https://github.com/gritzapp/gritz/commit/03a5230c6a4b1e6b3db5253e64cfdf6592b2509f))
* **webui:** show a task's agent as the agents list does ([faef878](https://github.com/gritzapp/gritz/commit/faef8789ebb30f6e2184ce44ae2c45211c6353a7))

## [5.3.0](https://github.com/gritzapp/gritz/compare/v5.2.0...v5.3.0) (2026-11-27)


### Features

* require a kind on every link ([#2452](https://github.com/gritzapp/gritz/issues/2452)) ([0421e3b](https://github.com/gritzapp/gritz/commit/0421e3b0e1e09df78147d1662ebc5fe304866e9e))
* split GitHub label_added and issue_comment by issue and PR ([#2450](https://github.com/gritzapp/gritz/issues/2450)) ([e27e414](https://github.com/gritzapp/gritz/commit/e27e414d816d9b285e5efb279f6df97ea2478ced))


### Miscellaneous

* catch up with v5.1.0 and v5.2.0 ([#2448](https://github.com/gritzapp/gritz/issues/2448)) ([70656e4](https://github.com/gritzapp/gritz/commit/70656e4d7f5fea039341168dfb65b56209daf17c))
* split GitHub label and comment event types by issue and PR ([#2451](https://github.com/gritzapp/gritz/issues/2451)) ([b914508](https://github.com/gritzapp/gritz/commit/b914508e5d6cf8ad288cb61a1271e52950a997a2))

## [5.2.0](https://github.com/gritzapp/gritz/compare/v5.1.0...v5.2.0) (2026-11-27)


### Features

* **webui:** redesign the web UI's lists, detail pages and task timeline ([#2446](https://github.com/gritzapp/gritz/issues/2446)) ([835060a](https://github.com/gritzapp/gritz/commit/835060a4417be9c5ae392646e95713101e4302f1))

## [5.1.0](https://github.com/gritzapp/gritz/compare/v5.0.0...v5.1.0) (2026-11-27)


### Features

* filter the task list by several agents ([#2443](https://github.com/gritzapp/gritz/issues/2443)) ([7960b9b](https://github.com/gritzapp/gritz/commit/7960b9b383696640eab3298c820f41b3a89eada6))
* per-schedule prompts for agents ([#2438](https://github.com/gritzapp/gritz/issues/2438)) ([92e81d1](https://github.com/gritzapp/gritz/commit/92e81d1bc9f1457b3ebde1ce2e052eef68aee652))
* per-trigger prompts for agents ([#2436](https://github.com/gritzapp/gritz/issues/2436)) ([0d43c1a](https://github.com/gritzapp/gritz/commit/0d43c1a5c8f4fd9d47186c9986971d850d9fb096))
* public per event entry of an agent's link kinds ([#2441](https://github.com/gritzapp/gritz/issues/2441)) ([bb15291](https://github.com/gritzapp/gritz/commit/bb15291f0122b23f66ff135d8d82d7d3f9beff2d))
* wake per event entry of an agent's link kinds ([#2445](https://github.com/gritzapp/gritz/issues/2445)) ([76379be](https://github.com/gritzapp/gritz/commit/76379beaf1697fa03bfec8cdbe10e999778b4c84))


### Miscellaneous

* describe agents in CLAUDE.md and the gritz skills ([828eb3d](https://github.com/gritzapp/gritz/commit/828eb3d6afcb9d1ed0ab463c06aaf743deb0baa9))

## [5.0.0](https://github.com/gritzapp/gritz/compare/v4.11.0...v5.0.0) (2026-11-27)


### ⚠ BREAKING CHANGES

* the schedule RPCs and MCP tools are removed; edit schedules with UpdateAgent (put_agent).
* schedules lose their instructions; a schedule whose instructions differed from its agent's prompt needs its agent's prompt updated.
* conditions on the events a link kind delivers ([#2391](https://github.com/gritzapp/gritz/issues/2391))
* schedules name an agent ([#2372](https://github.com/gritzapp/gritz/issues/2372))
* route events through agents ([#2371](https://github.com/gritzapp/gritz/issues/2371))

### Features

* agent features ([#2425](https://github.com/gritzapp/gritz/issues/2425)) ([04367ae](https://github.com/gritzapp/gritz/commit/04367aeec43f34aef39a636bf7d74c858afc2b22))
* **agent:** link kinds in the first-run brief ([#2375](https://github.com/gritzapp/gritz/issues/2375)) ([f0d12d0](https://github.com/gritzapp/gritz/commit/f0d12d0fcfd043a38d7b15684be3622bf03917af))
* conditions on the events a link kind delivers ([#2391](https://github.com/gritzapp/gritz/issues/2391)) ([6be1c8c](https://github.com/gritzapp/gritz/commit/6be1c8cbb51e3f33080883ac285a51a22f92283c))
* **eventrouter:** link types in the schema registry ([#2366](https://github.com/gritzapp/gritz/issues/2366)) ([2aeb813](https://github.com/gritzapp/gritz/commit/2aeb813459bc6b1f1bfa1cd0d749826ffe761dc9))
* features in the CLI and server MCP tools ([#2427](https://github.com/gritzapp/gritz/issues/2427)) ([ec684db](https://github.com/gritzapp/gritz/commit/ec684db0b07842875e1989990e961fddeb0a0125))
* filter the task list by agent ([#2390](https://github.com/gritzapp/gritz/issues/2390)) ([5c76c04](https://github.com/gritzapp/gritz/commit/5c76c047ab5ba7ba48c557b3d3bcd5d90dae4e40))
* **mcp:** agent tools ([#2380](https://github.com/gritzapp/gritz/issues/2380)) ([7683486](https://github.com/gritzapp/gritz/commit/7683486008216fa5fad150c67d4eb9d2073ecda4))
* register workspace feature declarations with the server ([#2423](https://github.com/gritzapp/gritz/issues/2423)) ([f0531e3](https://github.com/gritzapp/gritz/commit/f0531e36e0af479103b1a91eb0f7ff8108042fb8))
* remove the standalone schedule API ([#2421](https://github.com/gritzapp/gritz/issues/2421)) ([09843cf](https://github.com/gritzapp/gritz/commit/09843cf0d99523d265c2b6f1234077cd278ba8d9))
* route events through agents ([#2371](https://github.com/gritzapp/gritz/issues/2371)) ([bbc5acd](https://github.com/gritzapp/gritz/commit/bbc5acd6a807fb6b62b7b740b951baf08f0baed4))
* **runner:** declare workspace features in workspaces.yaml ([#2416](https://github.com/gritzapp/gritz/issues/2416)) ([59d8e40](https://github.com/gritzapp/gritz/commit/59d8e408a13ef3ceeff9b163112943520d0fbe82))
* **runner:** fold a task's workspace features into its workspace ([#2419](https://github.com/gritzapp/gritz/issues/2419)) ([142f886](https://github.com/gritzapp/gritz/commit/142f8861e779e5e0783e95b0eaa1f8947a4d508d))
* schedules in the agent ([#2406](https://github.com/gritzapp/gritz/issues/2406)) ([dcd281b](https://github.com/gritzapp/gritz/commit/dcd281be4bb648b516b253f682982b756d65a4a0))
* schedules name an agent ([#2372](https://github.com/gritzapp/gritz/issues/2372)) ([be87d56](https://github.com/gritzapp/gritz/commit/be87d56891cb62ce8c59746710d95c211abaf99a))
* **server:** agent validation and RPCs ([#2369](https://github.com/gritzapp/gritz/issues/2369)) ([7cdbd37](https://github.com/gritzapp/gritz/commit/7cdbd37671e36e1274336ca7eded95ea3ca91eb9))
* start scheduled tasks with their agent's prompt ([#2404](https://github.com/gritzapp/gritz/issues/2404)) ([3e90095](https://github.com/gritzapp/gritz/commit/3e90095a3b0218d658c8ed0a07ead33d231ec4f5))
* **store:** agents table and store ([#2368](https://github.com/gritzapp/gritz/issues/2368)) ([f4fc474](https://github.com/gritzapp/gritz/commit/f4fc47419e2a33d87f5e547f2aff7f0293b05960))
* task features ([#2426](https://github.com/gritzapp/gritz/issues/2426)) ([5aa5aa9](https://github.com/gritzapp/gritz/commit/5aa5aa94d30c83f2809e1fd918f9b4ce17911e4a))
* **webui:** agents page, agent pickers and per-agent test-event report ([#2382](https://github.com/gritzapp/gritz/issues/2382)) ([d49bbbc](https://github.com/gritzapp/gritz/commit/d49bbbc4fb4516f453a38823b0b32584a38c4759))
* **webui:** describe a schedule's cron expression in words ([#2424](https://github.com/gritzapp/gritz/issues/2424)) ([2d4589c](https://github.com/gritzapp/gritz/commit/2d4589c5b1261101877fdf9ddf1175113afdcbc1))
* **webui:** edit an agent's schedules in the agent editor ([#2418](https://github.com/gritzapp/gritz/issues/2418)) ([2b5d4dc](https://github.com/gritzapp/gritz/commit/2b5d4dc1135dfdedc6bf426ac1721c97ad51723a))
* **webui:** merge the new task page into the task page ([69221c5](https://github.com/gritzapp/gritz/commit/69221c552f0c48ddbbb803322ca123a869c060b0))
* **webui:** redesign the agent page ([#2392](https://github.com/gritzapp/gritz/issues/2392)) ([d93e142](https://github.com/gritzapp/gritz/commit/d93e142279f9a78fbf5eb2db00945eae55feea14))
* **webui:** redesign the custom event type form ([aebf5c4](https://github.com/gritzapp/gritz/commit/aebf5c484a4f865fccadd844278021d603a24c9a))
* **webui:** rename the link kinds heading to Links ([dab5892](https://github.com/gritzapp/gritz/commit/dab5892c9e1838a049e08884fec93add794bcd40))
* **webui:** show link kinds above triggers on the agent page ([b89a32b](https://github.com/gritzapp/gritz/commit/b89a32bfa218f0e9383063a3505bc655492af963))
* **webui:** show the agent in the task list ([4dd40df](https://github.com/gritzapp/gritz/commit/4dd40df0198626a898e1d8c1ddb82b7bed73ec0b))
* **webui:** workspace features in the agent editor and workspaces page ([#2430](https://github.com/gritzapp/gritz/issues/2430)) ([85f2d82](https://github.com/gritzapp/gritz/commit/85f2d82615c58750b3a5cfb62eab4aed2ff1e68b))


### Bug Fixes

* reject cron expressions that never occur ([#2429](https://github.com/gritzapp/gritz/issues/2429)) ([c576120](https://github.com/gritzapp/gritz/commit/c5761208ce9ac993901b3d06e86a47cb38c0dd0b)), closes [#2428](https://github.com/gritzapp/gritz/issues/2428)
* **webui:** keep the editor save bar pinned ([733df07](https://github.com/gritzapp/gritz/commit/733df07910c37d1590c5157544e13cad0de1b25e))


### Miscellaneous

* agent MCP tools ([#2381](https://github.com/gritzapp/gritz/issues/2381)) ([be54d69](https://github.com/gritzapp/gritz/commit/be54d695f1b39145b426f5cd35fcc960d6bcd75a))
* agent schedules and deleting an agent with schedules ([#2417](https://github.com/gritzapp/gritz/issues/2417)) ([f1d07da](https://github.com/gritzapp/gritz/commit/f1d07da7d881c24398ff2b9964274b8913300e55))
* agents are told their link kinds ([#2379](https://github.com/gritzapp/gritz/issues/2379)) ([f85acf0](https://github.com/gritzapp/gritz/commit/f85acf013096d26bfe983108fd223274ac68c4bd))
* agents replace routing rules and namespaces ([#2387](https://github.com/gritzapp/gritz/issues/2387)) ([a92ba01](https://github.com/gritzapp/gritz/commit/a92ba01251d2b3e6de35b8c256e0f60821390add))
* conditions on the events a link kind delivers ([#2393](https://github.com/gritzapp/gritz/issues/2393)) ([3bb8303](https://github.com/gritzapp/gritz/commit/3bb83035385b478546c57bca7a355a1bc7167262))
* **driverclient:** raise the test idle timeout to 1s ([#2376](https://github.com/gritzapp/gritz/issues/2376)) ([38f7414](https://github.com/gritzapp/gritz/commit/38f7414ff2a1822cc373bce356c04e73b9317f85))
* drop the removed schedule MCP tools and run_schedule ([#2422](https://github.com/gritzapp/gritz/issues/2422)) ([e0bf44d](https://github.com/gritzapp/gritz/commit/e0bf44dde0db782384e63e770fdf4e7f5ae2c596))
* edit schedules in the agent form and run an agent from the Agents list ([#2420](https://github.com/gritzapp/gritz/issues/2420)) ([37ff3b3](https://github.com/gritzapp/gritz/commit/37ff3b39345dda0b45d541f7c99acd3fd5751967))
* give the test Postgres service a health start period ([#2377](https://github.com/gritzapp/gritz/issues/2377)) ([cd8dc48](https://github.com/gritzapp/gritz/commit/cd8dc48188747a2520cd7a6596e906e5fb7d5f6d))
* run all tests uncached on master ([#2378](https://github.com/gritzapp/gritz/issues/2378)) ([a2a71fd](https://github.com/gritzapp/gritz/commit/a2a71fdb67eaae14ee1e5e0981cbedb0103e8c09))
* schedules name an agent ([#2374](https://github.com/gritzapp/gritz/issues/2374)) ([bf7cea3](https://github.com/gritzapp/gritz/commit/bf7cea3522cd25565cafa38e4efc32c841b2dcfe))
* start scheduled tasks with their agent's prompt ([#2405](https://github.com/gritzapp/gritz/issues/2405)) ([c69f5b4](https://github.com/gritzapp/gritz/commit/c69f5b479a1fdc75e92efcd1cb592066c6813b6a))
* the new task page creates the task on the first instruction ([#2397](https://github.com/gritzapp/gritz/issues/2397)) ([ee784c8](https://github.com/gritzapp/gritz/commit/ee784c8c5301f8768d75982e1651a233fb3f3bf6))
* the task list's agent column ([#2398](https://github.com/gritzapp/gritz/issues/2398)) ([64e04c5](https://github.com/gritzapp/gritz/commit/64e04c5c230e8f376ab3d3e69b181b2af0cb6a2d))
* the task list's agent filter ([#2394](https://github.com/gritzapp/gritz/issues/2394)) ([21231d7](https://github.com/gritzapp/gritz/commit/21231d7f149184eca25b2b512e3b8a782077132e))
* workspace features ([#2431](https://github.com/gritzapp/gritz/issues/2431)) ([feb626c](https://github.com/gritzapp/gritz/commit/feb626c4f7b6f8fa62dadad99b2f60d4e76c7b07))

## [4.11.0](https://github.com/gritzapp/gritz/compare/v4.10.0...v4.11.0) (2026-11-21)


### Features

* **agent:** add gritzrpc agent type ([#2349](https://github.com/gritzapp/gritz/issues/2349)) ([8dcf5a1](https://github.com/gritzapp/gritz/commit/8dcf5a14d5eb84857b2dbf09595b6403edb4ce50))
* **agent:** add gritzrpc wire package ([#2346](https://github.com/gritzapp/gritz/issues/2346)) ([e26df4d](https://github.com/gritzapp/gritz/commit/e26df4d404729067c25d467468aade7139494410))
* **workspace:** configure the gritzrpc agent type ([#2350](https://github.com/gritzapp/gritz/issues/2350)) ([0e5a614](https://github.com/gritzapp/gritz/commit/0e5a614a1db4c7be2dae1db696c4f21386724776))


### Miscellaneous

* **agent:** widen Agent.Prompt to take a Turn ([#2345](https://github.com/gritzapp/gritz/issues/2345)) ([cf2130e](https://github.com/gritzapp/gritz/commit/cf2130e4b40db0e7bff478afe8eb812e2f5d7369))
* document the gritzrpc agent type ([#2351](https://github.com/gritzapp/gritz/issues/2351)) ([4b51e2c](https://github.com/gritzapp/gritz/commit/4b51e2ce262b3102651969373e801714804e9a3f))
* generate docs from push events instead of in code PRs ([#2352](https://github.com/gritzapp/gritz/issues/2352)) ([17b7c36](https://github.com/gritzapp/gritz/commit/17b7c3658ad7e470c04a8a286c9acb471ccbbc05))
* **skills:** add a release-notes skill ([#2337](https://github.com/gritzapp/gritz/issues/2337)) ([60e47c2](https://github.com/gritzapp/gritz/commit/60e47c2ccb446917da417f6daf8d0fb9545b887b))

## [4.10.0](https://github.com/gritzapp/gritz/compare/v4.9.0...v4.10.0) (2026-11-21)


### Features

* **events:** add a glob condition op to routing rules ([#2277](https://github.com/gritzapp/gritz/issues/2277)) ([d3b586a](https://github.com/gritzapp/gritz/commit/d3b586ac336d280753fb8ee0f1384db24e51af65))
* **events:** extract github push events ([#2280](https://github.com/gritzapp/gritz/issues/2280)) ([218e0ae](https://github.com/gritzapp/gritz/commit/218e0aef7486d8cdc6efab4d08cf4d5975a5f06f))
* **events:** register the github push event type ([#2284](https://github.com/gritzapp/gritz/issues/2284)) ([7216cab](https://github.com/gritzapp/gritz/commit/7216cab3863f921cf2065fe8996cf87578ad6177))
* **github:** emit check_run_completed for completed check runs ([#2329](https://github.com/gritzapp/gritz/issues/2329)) ([fa78548](https://github.com/gritzapp/gritz/commit/fa78548a812b3fc841cec3800b70039ef0e26ac9))
* **github:** emit pull_request_check_run_completed per same-repo PR ([#2332](https://github.com/gritzapp/gritz/issues/2332)) ([1c0667c](https://github.com/gritzapp/gritz/commit/1c0667c38f5aecf63523d32e674d480f9b74dade))
* **github:** group an Actions workflow run's jobs under one routing key ([#2331](https://github.com/gritzapp/gritz/issues/2331)) ([c60139c](https://github.com/gritzapp/gritz/commit/c60139c3f65fc37000055bf323167a23f71ebf13))
* **mcp:** add reset_sandbox tool ([#2336](https://github.com/gritzapp/gritz/issues/2336)) ([ffa5eef](https://github.com/gritzapp/gritz/commit/ffa5eef045f79a029e2d6c8d393ef3340de21fe8))
* **proto:** add the reset command, lifecycle kinds and ResetSandbox messages ([#2252](https://github.com/gritzapp/gritz/issues/2252)) ([063f082](https://github.com/gritzapp/gritz/commit/063f082af74f975c34b3fce80d7243081e7b83c9))
* **runner:** add the auto_reset workspace option ([#2294](https://github.com/gritzapp/gritz/issues/2294)) ([c263c05](https://github.com/gritzapp/gritz/commit/c263c05d7e787a339490436b3db8b7567affb22a))
* **runner:** handle the reset command ([#2270](https://github.com/gritzapp/gritz/issues/2270)) ([06585b1](https://github.com/gritzapp/gritz/commit/06585b138a1792a79ebd67bfe59a8b2a19a8f549))
* **runner:** record an automatic reset with the reset runner event ([#2296](https://github.com/gritzapp/gritz/issues/2296)) ([412829d](https://github.com/gritzapp/gritz/commit/412829d82e588d242a6558e88b30d03eec7c142c))
* **runner:** replace a gone sandbox at boot with auto_reset ([#2304](https://github.com/gritzapp/gritz/issues/2304)) ([d124fda](https://github.com/gritzapp/gritz/commit/d124fda35ee41f357ccd90c1d487ada75dee4929))
* **server:** add the ResetSandbox RPC ([#2276](https://github.com/gritzapp/gritz/issues/2276)) ([274cc3e](https://github.com/gritzapp/gritz/commit/274cc3e57566936a74e5d3b3742c4fe590e58d23))
* **server:** cap the number of orgs per user ([#2268](https://github.com/gritzapp/gritz/issues/2268)) ([1d997ff](https://github.com/gritzapp/gritz/commit/1d997ff2a43458187a4e4ba0a975b235b322560e))
* **webui:** add a Reset sandbox task action ([#2279](https://github.com/gritzapp/gritz/issues/2279)) ([c139bea](https://github.com/gritzapp/gritz/commit/c139bea7df5670297b780c04ef2d13e9bac49492))
* **webui:** give sandbox reset timeline entries their own category ([#2288](https://github.com/gritzapp/gritz/issues/2288)) ([5bf3768](https://github.com/gritzapp/gritz/commit/5bf3768fcb57157882b396cbed685cfa46818176))
* **webui:** offer the glob op in the routing rule form ([#2278](https://github.com/gritzapp/gritz/issues/2278)) ([65b6ad6](https://github.com/gritzapp/gritz/commit/65b6ad648ff7261943244f28060a3031c804eac5))


### Bug Fixes

* **runner:** report each restored task's state once on startup ([#2301](https://github.com/gritzapp/gritz/issues/2301)) ([54e8c9a](https://github.com/gritzapp/gritz/commit/54e8c9a62628c40071765e5782bd3c218d1b327f))
* **runner:** sync the task log before runners act at startup ([#2311](https://github.com/gritzapp/gritz/issues/2311)) ([a683392](https://github.com/gritzapp/gritz/commit/a683392b90a605aa606fdf7c305b4f80405f0bb6))
* **server:** report client-cancelled RPCs as Canceled, not Internal ([#2330](https://github.com/gritzapp/gritz/issues/2330)) ([50238b1](https://github.com/gritzapp/gritz/commit/50238b12493da1a68c11ab5853b9d2d88a09cb2f)), closes [#2328](https://github.com/gritzapp/gritz/issues/2328)
* **shell:** start the debug shell with the run's environment ([#2305](https://github.com/gritzapp/gritz/issues/2305)) ([c0da23b](https://github.com/gritzapp/gritz/commit/c0da23b4d898d5110a53d9c0f2b3a572fbb6f7dd))


### Miscellaneous

* describe the gritz shell run environment ([#2306](https://github.com/gritzapp/gritz/issues/2306)) ([fcc33ea](https://github.com/gritzapp/gritz/commit/fcc33ea0e9d0159d42ecb60d4191f7c1b7ffc150)), closes [#2303](https://github.com/gritzapp/gritz/issues/2303)
* **docker:** remove test containers with a live context ([#2254](https://github.com/gritzapp/gritz/issues/2254)) ([d546bc2](https://github.com/gritzapp/gritz/commit/d546bc2154bb7bff94cdd643eabb61b3d926b48e))
* **docker:** run sandbox tests in parallel ([#2256](https://github.com/gritzapp/gritz/issues/2256)) ([54f4aaa](https://github.com/gritzapp/gritz/commit/54f4aaaff14a322f888a4b7599a56e2b74f12816))
* **docs:** publish gh-pages as a single orphan commit ([#2295](https://github.com/gritzapp/gritz/issues/2295)) ([c4cde10](https://github.com/gritzapp/gritz/commit/c4cde10eddf470816abb6950c3ef7484ad5d38ab)), closes [#2289](https://github.com/gritzapp/gritz/issues/2289)
* document auto_reset for a gone sandbox ([#2313](https://github.com/gritzapp/gritz/issues/2313)) ([9859da1](https://github.com/gritzapp/gritz/commit/9859da18e66d3e941af331586aa1e287b94c034f))
* document GitHub check run events ([#2333](https://github.com/gritzapp/gritz/issues/2333)) ([7d14f94](https://github.com/gritzapp/gritz/commit/7d14f9471ce830ff221b75f26fd98475f70b85a1))
* document github push events and the glob op ([#2287](https://github.com/gritzapp/gritz/issues/2287)) ([42dadc5](https://github.com/gritzapp/gritz/commit/42dadc593480e2c498163e6513e828744511549e))
* document resetting a task's sandbox ([#2283](https://github.com/gritzapp/gritz/issues/2283)) ([5d902eb](https://github.com/gritzapp/gritz/commit/5d902eb2929c48f52a9a1fc151d6fc479741c13e))
* **e2e:** filter a task's events with Task.FilterEvents ([#2314](https://github.com/gritzapp/gritz/issues/2314)) ([8e44a9e](https://github.com/gritzapp/gritz/commit/8e44a9eb905b56447d15f67fc8fce502274559cd))
* **e2e:** move the harness into internal/e2e/harness ([#2258](https://github.com/gritzapp/gritz/issues/2258)) ([62d45a1](https://github.com/gritzapp/gritz/commit/62d45a1806886ab924d1bd1a75e1278606f3cc66))
* **github:** extract a slice of events per webhook delivery ([#2327](https://github.com/gritzapp/gritz/issues/2327)) ([86c14a7](https://github.com/gritzapp/gritz/commit/86c14a7473f1be1ef5679f8dbbf40827eacdc9ad))
* **runner:** start restored runners as Load finds them ([#2262](https://github.com/gritzapp/gritz/issues/2262)) ([f3d415b](https://github.com/gritzapp/gritz/commit/f3d415b4d7765b39fe24ac46d1b548211a089c3c))
* skip Go tests on docs-only changes ([#2316](https://github.com/gritzapp/gritz/issues/2316)) ([5482898](https://github.com/gritzapp/gritz/commit/548289875bb21fe3d663326c53a1c9ea5ba1687f))
* **test:** run test Postgres without durability ([#2257](https://github.com/gritzapp/gritz/issues/2257)) ([8bef76b](https://github.com/gritzapp/gritz/commit/8bef76b173bc2eb7b442d5f1f52dfa15dff4a1d8))

## [4.9.0](https://github.com/gritzapp/gritz/compare/v4.8.0...v4.9.0) (2026-11-19)


### Features

* **apiserver:** resolve task variables in CreateTask and add GetRunSpecInputs ([#2237](https://github.com/gritzapp/gritz/issues/2237)) ([1711220](https://github.com/gritzapp/gritz/commit/17112206e40587b6502eb68be205b9761f3ee723))
* **atlassian:** add Jira issue created event ([#2236](https://github.com/gritzapp/gritz/issues/2236)) ([7fb6fb2](https://github.com/gritzapp/gritz/commit/7fb6fb2acddab7736199fd6eb96b4baaf4448ca6)), closes [#2219](https://github.com/gritzapp/gritz/issues/2219)
* **cli:** set task variables with gritz task create --var and MCP create_task ([#2239](https://github.com/gritzapp/gritz/issues/2239)) ([aad3494](https://github.com/gritzapp/gritz/commit/aad34945f4caa9d6f5ec9fe4c1198a99cc581383))
* **routing:** set task variables on routing rules ([#2245](https://github.com/gritzapp/gritz/issues/2245)) ([1b41e91](https://github.com/gritzapp/gritz/commit/1b41e917e825593ef92d0e27958194179ae33fc6))
* **runner:** inject task variables into the run environment ([#2238](https://github.com/gritzapp/gritz/issues/2238)) ([cf6d8b3](https://github.com/gritzapp/gritz/commit/cf6d8b32ea74ec2a7367167ce3ab227e2e18bf7b))
* **runner:** read --concurrency from GRITZ_CONCURRENCY ([#2211](https://github.com/gritzapp/gritz/issues/2211)) ([7c15eb6](https://github.com/gritzapp/gritz/commit/7c15eb6ec78b6cdfda19339dc0dc4c451208c219))
* **schedules:** set task variables on schedules and resolve them on the runner ([#2243](https://github.com/gritzapp/gritz/issues/2243)) ([7da75b5](https://github.com/gritzapp/gritz/commit/7da75b5f2758a1e7c710a004a0075a7063d1788e))
* **store:** store task variables and workspace declarations ([#2234](https://github.com/gritzapp/gritz/issues/2234)) ([0489250](https://github.com/gritzapp/gritz/commit/0489250ee0deec269c467a2edfb96172868e4065))
* **taskvar:** add task variable validation and resolution ([#2232](https://github.com/gritzapp/gritz/issues/2232)) ([bfecde8](https://github.com/gritzapp/gritz/commit/bfecde876da717722ac7c6a3941a62c310e6c2a3))
* **webui:** set task variables on the new-task page and show them on the task page ([#2240](https://github.com/gritzapp/gritz/issues/2240)) ([3635f75](https://github.com/gritzapp/gritz/commit/3635f757227714727346e9296b6a1fe8de477fb6))
* **workspace:** declare task variables in workspaces.yaml ([#2233](https://github.com/gritzapp/gritz/issues/2233)) ([1d3eff9](https://github.com/gritzapp/gritz/commit/1d3eff9a99954a2c382950d706f38b11fd87102f))


### Bug Fixes

* look up org members by email case-insensitively ([#2253](https://github.com/gritzapp/gritz/issues/2253)) ([48ecb01](https://github.com/gritzapp/gritz/commit/48ecb0189a63315af1522fde4d266e8bb622e177))


### Miscellaneous

* **deps:** update dependency @bufbuild/protobuf to v2.16.0 ([#2196](https://github.com/gritzapp/gritz/issues/2196)) ([ebf15f0](https://github.com/gritzapp/gritz/commit/ebf15f00fa864fd94536a02887b275a497e2dc17))
* **deps:** update dependency @bufbuild/protobuf to v2.17.0 ([#2207](https://github.com/gritzapp/gritz/issues/2207)) ([d5dd979](https://github.com/gritzapp/gritz/commit/d5dd9795b641bad7801b4882de67f0a79c3225cb))
* **deps:** update dependency @bufbuild/protoc-gen-es to v2.16.0 ([#2200](https://github.com/gritzapp/gritz/issues/2200)) ([938f44e](https://github.com/gritzapp/gritz/commit/938f44ebfc33d91cc59d13e32ca5cd7c26bbc97e))
* **deps:** update dependency @bufbuild/protoc-gen-es to v2.17.0 ([#2208](https://github.com/gritzapp/gritz/issues/2208)) ([29bb88a](https://github.com/gritzapp/gritz/commit/29bb88a492a0ac84927177b61cb83d11c242c6cc))
* **deps:** update dependency @types/node to v24.19.2 ([#2195](https://github.com/gritzapp/gritz/issues/2195)) ([8deaccb](https://github.com/gritzapp/gritz/commit/8deaccb604be11eec3ded17acb5cf3efa2eb5888))
* **deps:** update tanstack-router monorepo ([#2212](https://github.com/gritzapp/gritz/issues/2212)) ([6e5cd97](https://github.com/gritzapp/gritz/commit/6e5cd97e40ba90afdf0d4a984c3c73ba0e2606a9))
* **dev:** add a dev workspace with task variables ([e191ab1](https://github.com/gritzapp/gritz/commit/e191ab141ea04938197f90db21874bbf0f1d23ca))

## [4.8.0](https://github.com/gritzapp/gritz/compare/v4.7.0...v4.8.0) (2026-11-09)


### Features

* add install script ([#2190](https://github.com/gritzapp/gritz/issues/2190)) ([3320b98](https://github.com/gritzapp/gritz/commit/3320b9860908e5a56d16295eed75d5a7e4108ad5))
* **agent:** sign posts with a gritz task badge ([#2201](https://github.com/gritzapp/gritz/issues/2201)) ([c554f53](https://github.com/gritzapp/gritz/commit/c554f534c0ac4af9dc19cc2fc73472d5bd65ea9f))
* **server:** serve task badge JSON for shields.io ([#2199](https://github.com/gritzapp/gritz/issues/2199)) ([1dbfe6d](https://github.com/gritzapp/gritz/commit/1dbfe6d0bd1d6cdea49a18ec126d8d212bb9d4a8))


### Bug Fixes

* **webui:** offer immediate auto-archive in the schedule form ([#2197](https://github.com/gritzapp/gritz/issues/2197)) ([2a675d6](https://github.com/gritzapp/gritz/commit/2a675d6a628d52afa95398e0a78e12a1fe7c5434))


### Miscellaneous

* document installing the gritz CLI ([#2192](https://github.com/gritzapp/gritz/issues/2192)) ([036dfa6](https://github.com/gritzapp/gritz/commit/036dfa6edc652d76ac4736770137945d8d51931d))

## [4.7.0](https://github.com/gritzapp/gritz/compare/v4.6.0...v4.7.0) (2026-11-09)


### Features

* publish release archives with GoReleaser ([#2188](https://github.com/gritzapp/gritz/issues/2188)) ([23498bb](https://github.com/gritzapp/gritz/commit/23498bb4889817db9b6ab96cb616ea6fa1465775))

## [4.6.0](https://github.com/gritzapp/gritz/compare/v4.5.0...v4.6.0) (2026-11-09)


### Features

* **agent:** add process agent type that runs a configured command ([#2180](https://github.com/gritzapp/gritz/issues/2180)) ([3bc5a00](https://github.com/gritzapp/gritz/commit/3bc5a00709b61778b91406294c926d5a8381144b))


### Bug Fixes

* **configfile:** don't suggest --key in the missing-org login hint ([#2178](https://github.com/gritzapp/gritz/issues/2178)) ([468a183](https://github.com/gritzapp/gritz/commit/468a183f7c5c6d887793f5862fd6373816928c7e))
* report the VCS revision instead of Go's pseudo-version ([#2176](https://github.com/gritzapp/gritz/issues/2176)) ([b4402d0](https://github.com/gritzapp/gritz/commit/b4402d021523f254144cfad64528c2d2e2c99f11))


### Miscellaneous

* add .gritz.yml ([896312c](https://github.com/gritzapp/gritz/commit/896312ce78bf790e8f5b11a0db09f7333b686ef6))
* add dev org to .gritz.yml and document the local dev stack in CLAUDE.md ([425939c](https://github.com/gritzapp/gritz/commit/425939cfe21d4f2ca8d52dfce0551bd6eb18425d))
* move README setup section below the Web UI screenshot ([05bda96](https://github.com/gritzapp/gritz/commit/05bda96051e51436a37666718a1fed0aaf2ce073))
* **skills:** pass org to the channel mute tools in the orchestrator skill ([#2179](https://github.com/gritzapp/gritz/issues/2179)) ([a47a044](https://github.com/gritzapp/gritz/commit/a47a044f8bcc8c0b50d7536ce34faaf813f62460))

## [4.5.0](https://github.com/gritzapp/gritz/compare/v4.4.0...v4.5.0) (2026-11-09)


### Features

* **api:** add GetCaller to report the caller's org ([#2096](https://github.com/gritzapp/gritz/issues/2096)) ([e997e68](https://github.com/gritzapp/gritz/commit/e997e683fa363e250e0ac83e40552a1ba23a93dc))
* **cli:** add --config to use a single config file ([#2167](https://github.com/gritzapp/gritz/issues/2167)) ([f66122b](https://github.com/gritzapp/gritz/commit/f66122bb864e5f4610009b420ed4bf3bccf75425))
* **cli:** add gritz login ([#2110](https://github.com/gritzapp/gritz/issues/2110)) ([93698f3](https://github.com/gritzapp/gritz/commit/93698f394c92aecefa349acd0c7527b9158beb5c))
* **cli:** add Merged.Entries and default the server in Lookup ([#2152](https://github.com/gritzapp/gritz/issues/2152)) ([7614387](https://github.com/gritzapp/gritz/commit/761438705ef122ebd212017ff6d15427ab39f96c))
* **cli:** gritz login --list ([#2155](https://github.com/gritzapp/gritz/issues/2155)) ([7fa7859](https://github.com/gritzapp/gritz/commit/7fa78596c4929d5b589f7903c105ca71990b732e))
* **cli:** load, merge and select .gritz.yml files ([#2107](https://github.com/gritzapp/gritz/issues/2107)) ([bdcd40a](https://github.com/gritzapp/gritz/commit/bdcd40aca5d34c091a179826fb848d2db1c561de))
* **cli:** log in with the browser ([#2143](https://github.com/gritzapp/gritz/issues/2143)) ([bcf567f](https://github.com/gritzapp/gritz/commit/bcf567f269d37f2e156f18ab619326989284e70e))
* **cli:** refresh_token entries in .gritz.yml ([#2141](https://github.com/gritzapp/gritz/issues/2141)) ([0ad38d3](https://github.com/gritzapp/gritz/commit/0ad38d3735e62302446058908d4cd0d3b4aede2e))
* **cli:** rename .gritz.yml default to org, default login server ([#2130](https://github.com/gritzapp/gritz/issues/2130)) ([53c2b71](https://github.com/gritzapp/gritz/commit/53c2b7179e5e106bafd4e9ba200d5054fb3921bd))
* **cli:** require --key with --server ([#2140](https://github.com/gritzapp/gritz/issues/2140)) ([6656be4](https://github.com/gritzapp/gritz/commit/6656be4d5511592a87eaec00a671865698a3e0e0))
* **cli:** select org from .gritz.yml in every command, drop config.json ([#2120](https://github.com/gritzapp/gritz/issues/2120)) ([bd41998](https://github.com/gritzapp/gritz/commit/bd41998a155b24f6b9ed72dbb890af297a8adeed))
* **cli:** support .gritz.local.yml overrides ([#2164](https://github.com/gritzapp/gritz/issues/2164)) ([b4c5db2](https://github.com/gritzapp/gritz/commit/b4c5db2d7d917ce5ee58fff50f56d7d8fd6aaf6f))
* **docs:** add a Diagrams sidebar group and hide the player overlay ([#2076](https://github.com/gritzapp/gritz/issues/2076)) ([448486a](https://github.com/gritzapp/gritz/commit/448486ace550a2d845e98ad62011fadcd85a0b70))
* **docs:** add diagram embeds to docs pages ([#2073](https://github.com/gritzapp/gritz/issues/2073)) ([44771f8](https://github.com/gritzapp/gritz/commit/44771f823bfa488bf3ae246a8ec0fa71821495c9))
* **docs:** build the diagrams into the docs site with an inline player ([#2075](https://github.com/gritzapp/gritz/issues/2075)) ([d8c439c](https://github.com/gritzapp/gritz/commit/d8c439cc9491be65202c63f27fa026a508386996))
* **docs:** generate API reference pages for messages and enums ([#2109](https://github.com/gritzapp/gritz/issues/2109)) ([82e4f6c](https://github.com/gritzapp/gritz/commit/82e4f6c00fe9b297138b986955d08e28571ee3f5))
* **docs:** scaffold the Starlight docs site ([0ef10ad](https://github.com/gritzapp/gritz/commit/0ef10ad1f14036986f11eb34c8cb42a6dcdc924f))
* **docs:** serve Markdown and llms.txt for agents ([#2057](https://github.com/gritzapp/gritz/issues/2057)) ([6045056](https://github.com/gritzapp/gritz/commit/60450565675c07e212aa798f39a517a5c54bb97f))
* **mcp:** describe the admin tools in the server instructions ([#2132](https://github.com/gritzapp/gritz/issues/2132)) ([5fcb23b](https://github.com/gritzapp/gritz/commit/5fcb23b733af88550a1bdf86476b5958392c4e28))
* **mcp:** event and custom event type tools ([#2125](https://github.com/gritzapp/gritz/issues/2125)) ([cc98bb3](https://github.com/gritzapp/gritz/commit/cc98bb3ea17a4aaee5f3b3d9e43c966e4ba44b09))
* **mcp:** fuller task management tools ([#2121](https://github.com/gritzapp/gritz/issues/2121)) ([7b1d486](https://github.com/gritzapp/gritz/commit/7b1d486e1daaf1dedefbea6c99dc27ca5f35b3f4))
* **mcp:** org tools ([#2131](https://github.com/gritzapp/gritz/issues/2131)) ([3e52910](https://github.com/gritzapp/gritz/commit/3e5291073705f91ca94b22a32ed517883f267685))
* **mcp:** per-org channel notifications ([#2156](https://github.com/gritzapp/gritz/issues/2156)) ([fbd664a](https://github.com/gritzapp/gritz/commit/fbd664a1ecb72328f667158699d9aa2f89ec69e7))
* **mcp:** point MCP clients at the docs ([#2147](https://github.com/gritzapp/gritz/issues/2147)) ([f4e6e4a](https://github.com/gritzapp/gritz/commit/f4e6e4aad49d122060971ca6122f73ca89ec5a83))
* **mcp:** report notification stream health on the channel ([#2174](https://github.com/gritzapp/gritz/issues/2174)) ([333fe57](https://github.com/gritzapp/gritz/commit/333fe57b5012b31649714fdd5fa2ec64b977ff33))
* **mcp:** schedule tools ([#2128](https://github.com/gritzapp/gritz/issues/2128)) ([f556b0f](https://github.com/gritzapp/gritz/commit/f556b0fd8119305583d3ffe002003c97677b073e))
* **mcp:** switch between orgs in gritz mcp ([#2158](https://github.com/gritzapp/gritz/issues/2158)) ([f7f259b](https://github.com/gritzapp/gritz/commit/f7f259b0e229bcf2462a7af6d7000bc2307f8b8c))
* **webui:** use the docs site's grey scale in the dark theme ([#2172](https://github.com/gritzapp/gritz/issues/2172)) ([be6ce54](https://github.com/gritzapp/gritz/commit/be6ce549dd895574c1ca0fa0940cb9b8b0b8fed3))


### Bug Fixes

* **ci:** stop preview removal leaving CNAME and .nojekyll behind ([#2058](https://github.com/gritzapp/gritz/issues/2058)) ([475f330](https://github.com/gritzapp/gritz/commit/475f33068ecf817f903474d73530ef8a8e92733a))
* **cli:** keep auto-archive on task update without --auto-archive ([#2080](https://github.com/gritzapp/gritz/issues/2080)) ([7d47613](https://github.com/gritzapp/gritz/commit/7d476138c95b13e3ba81bfdce04c1c7c03b1b234))
* **eventrouter:** populate body with issue/PR descriptions and fix url help ([#2085](https://github.com/gritzapp/gritz/issues/2085)) ([7b65ac7](https://github.com/gritzapp/gritz/commit/7b65ac75443e520126d58ef350fd6357a8db1144))
* **events:** route custom test events like the webhook ([#2127](https://github.com/gritzapp/gritz/issues/2127)) ([b0a1ed0](https://github.com/gritzapp/gritz/commit/b0a1ed07c73743cf05013616477f1968201d1f27))
* **mcp:** return 401 with WWW-Authenticate on /mcp without a bearer token ([#2083](https://github.com/gritzapp/gritz/issues/2083)) ([3dfa022](https://github.com/gritzapp/gritz/commit/3dfa0221de9e9627d9b57c52204edf9091001392))
* **runner:** repair stale network attachments when booting a docker sandbox ([#2171](https://github.com/gritzapp/gritz/issues/2171)) ([fced943](https://github.com/gritzapp/gritz/commit/fced94355e7bf1d212f14be76d2e43007b78a8d4))
* **server:** correct the auth key flag usage strings ([#2078](https://github.com/gritzapp/gritz/issues/2078)) ([eb67e82](https://github.com/gritzapp/gritz/commit/eb67e829a0c7db53f618d1c5e1c4be94b55caac2))
* stop auto-archiving drafts and correct routing/task form help ([#2086](https://github.com/gritzapp/gritz/issues/2086)) ([bc1b6f3](https://github.com/gritzapp/gritz/commit/bc1b6f36a48c9b79c2c637595f4f5f78da63f6c3))
* **webui:** remove the doubled top padding from form cards ([#2173](https://github.com/gritzapp/gritz/issues/2173)) ([4f2c154](https://github.com/gritzapp/gritz/commit/4f2c1542963a54b4ace8ba4178dbfeb6469102b5))


### Miscellaneous

* add concepts and using-gritz pages ([#2063](https://github.com/gritzapp/gritz/issues/2063)) ([9ee0953](https://github.com/gritzapp/gritz/commit/9ee0953fcc2b6b0e14f9d79729ff54baf759e480))
* add integrations and reference pages ([#2067](https://github.com/gritzapp/gritz/issues/2067)) ([71d416c](https://github.com/gritzapp/gritz/commit/71d416c614c9cfa3c0b1079f727b191e187cda4a))
* add the docs-in-sync rule and link the docs site ([#2059](https://github.com/gritzapp/gritz/issues/2059)) ([03c446b](https://github.com/gritzapp/gritz/commit/03c446bd0aeaa5d80f913fe4c231bfcafd833649))
* add the operators section ([#2060](https://github.com/gritzapp/gritz/issues/2060)) ([f19746e](https://github.com/gritzapp/gritz/commit/f19746e9e75c742e7190252bda56bbe18f46d821))
* **cli:** default LoadOptions.Dir to the working directory ([#2146](https://github.com/gritzapp/gritz/issues/2146)) ([b89e981](https://github.com/gritzapp/gritz/commit/b89e9816125ab3a2269050a50a2f73f247729db5))
* **client:** take bearer tokens from a token source ([#2138](https://github.com/gritzapp/gritz/issues/2138)) ([0cb9548](https://github.com/gritzapp/gritz/commit/0cb95488744802c77c9e33a4ee92c9808737eda3))
* **cli:** remove gritz prune ([#2079](https://github.com/gritzapp/gritz/issues/2079)) ([d0a8186](https://github.com/gritzapp/gritz/commit/d0a8186322cf28ebe2ef43ddc926c9712da5bc8e)), closes [#2061](https://github.com/gritzapp/gritz/issues/2061)
* **cli:** return the selected config from Resolve ([#2162](https://github.com/gritzapp/gritz/issues/2162)) ([f31879f](https://github.com/gritzapp/gritz/commit/f31879fb4f970473d59d6ebbaf0ca98c66ade3e0)), closes [#2161](https://github.com/gritzapp/gritz/issues/2161)
* **diagrams:** publish diagrams under /diagrams/ ([95f3364](https://github.com/gritzapp/gritz/commit/95f3364baa54d327f4d8c33eb1bf7784272bb165))
* **diagrams:** update the create-task diagram ([#2077](https://github.com/gritzapp/gritz/issues/2077)) ([dadb310](https://github.com/gritzapp/gritz/commit/dadb31046ca618835396ff635ada2cbd250b43cc))
* **docs:** publish docs previews for PRs ([#2056](https://github.com/gritzapp/gritz/issues/2056)) ([642088f](https://github.com/gritzapp/gritz/commit/642088fe2690e73f672b58295137e613b7636cd0))
* **docs:** publish the docs site to docs.gritz.dev ([d9ba2bc](https://github.com/gritzapp/gritz/commit/d9ba2bc9edf08a81834b14a9890ec693e81f453e))
* document browser login ([#2144](https://github.com/gritzapp/gritz/issues/2144)) ([3f68594](https://github.com/gritzapp/gritz/commit/3f68594d35a99b289186745022f4b0dc5f8ab7a9))
* document custom events ([#2055](https://github.com/gritzapp/gritz/issues/2055)) ([3329922](https://github.com/gritzapp/gritz/commit/332992244078508d738a59f8e7a98d13a78b1313))
* events arrive by webhook, not polling ([a5a9d1b](https://github.com/gritzapp/gritz/commit/a5a9d1bbaf2b3205d5b1062d5340f939174a5179))
* fix proposal statuses ([#2089](https://github.com/gritzapp/gritz/issues/2089)) ([da1b745](https://github.com/gritzapp/gritz/commit/da1b745de1d4acac934568522fae2f9884d00278))
* mark the API reference docs proposal implemented ([#2112](https://github.com/gritzapp/gritz/issues/2112)) ([8c6bac6](https://github.com/gritzapp/gritz/commit/8c6bac6c939051b3c6aeed0c5ba002cd0e2f8b8d))
* mark the multi-org CLI auth proposal implemented ([51cc8f1](https://github.com/gritzapp/gritz/commit/51cc8f1af2a08899268f82e2109499c7f1ea8cf8))
* **mcp:** split mcpserver into per-domain files ([#2119](https://github.com/gritzapp/gritz/issues/2119)) ([91127f6](https://github.com/gritzapp/gritz/commit/91127f6670860f2397c980042f6995b321c6d69f))
* **mcp:** tools take the service from a ServiceFunc ([#2154](https://github.com/gritzapp/gritz/issues/2154)) ([db07f6b](https://github.com/gritzapp/gritz/commit/db07f6b16c7d2ca8563556754f4ea2e250cbe116))
* move docs site proposal to implemented ([b8289fd](https://github.com/gritzapp/gritz/commit/b8289fd2b1bb923969fe806834d01e5b97e6a1f9))
* **proto:** clean up gritz.proto comments for the API reference ([#2108](https://github.com/gritzapp/gritz/issues/2108)) ([f535cd3](https://github.com/gritzapp/gritz/commit/f535cd33cce0256a5368d16d5a4b864efbd861f7))
* publish design proposals in the docs site ([#2088](https://github.com/gritzapp/gritz/issues/2088)) ([0ab48d6](https://github.com/gritzapp/gritz/commit/0ab48d6476be72da562fce3326e0d072d8a14454))
* reject the agent skills discovery proposal ([ea0fa3d](https://github.com/gritzapp/gritz/commit/ea0fa3d710473f1d191a880fe26670713a166a62))
* reject the Ory Network auth proposal ([afed36e](https://github.com/gritzapp/gritz/commit/afed36ec6f1b1aa113e3fdb52dcb7941235916ab))
* reject the provider-agnostic OIDC proposal ([713064c](https://github.com/gritzapp/gritz/commit/713064c292b395bfcb0a9d3969e7b34058a07a20))
* replace generated API pages with an embedded gritz.proto ([#2111](https://github.com/gritzapp/gritz/issues/2111)) ([cbc3007](https://github.com/gritzapp/gritz/commit/cbc3007ecbdd07ebd07c78084f2e0e2cdb2ef8ea))
* show the gritz logo on the docs site ([#2170](https://github.com/gritzapp/gritz/issues/2170)) ([56aa3f0](https://github.com/gritzapp/gritz/commit/56aa3f03223aeaf7ac16444f444ba43fa38ef9b3))
* sweep docs previews in the master deploy and stop dropping gh-pages runs ([#2169](https://github.com/gritzapp/gritz/issues/2169)) ([699ef6c](https://github.com/gritzapp/gritz/commit/699ef6cf3feb9dfa79ad43780534289a010eb390))
* tell agents what belongs in the user docs ([#2087](https://github.com/gritzapp/gritz/issues/2087)) ([11e6236](https://github.com/gritzapp/gritz/commit/11e6236dbc8cab556cd48e5b17afd5e9005c9acd))
* trim the README and move the schema diagram to the docs ([#2071](https://github.com/gritzapp/gritz/issues/2071)) ([5009e52](https://github.com/gritzapp/gritz/commit/5009e52781f8b80059be544c3013da4551368c6f))
* update the schema diagram to match schema.sql ([#2082](https://github.com/gritzapp/gritz/issues/2082)) ([37dd479](https://github.com/gritzapp/gritz/commit/37dd4792af1d3793db56e9c54c403a67b08b3fe6)), closes [#2072](https://github.com/gritzapp/gritz/issues/2072)

## [4.4.0](https://github.com/gritzapp/gritz/compare/v4.3.0...v4.4.0) (2026-11-07)


### Features

* **apiauth:** require a bearer token on the custom event webhook ([47afc2a](https://github.com/gritzapp/gritz/commit/47afc2a3166c44261d621a8c4133cd318acfed7b))
* **apiserver:** add custom event type RPCs ([1377cfb](https://github.com/gritzapp/gritz/commit/1377cfb409974b6153f71c250b97fdb409d3c754))
* **apiserver:** validate routing rules against org custom event types ([9ea23e6](https://github.com/gritzapp/gritz/commit/9ea23e660a61713cee96ca33a1b8320ad5f88a73))
* **cmpx:** add OnlyProtoFields ([5ae5a1b](https://github.com/gritzapp/gritz/commit/5ae5a1ba24852f29cb8778a8003b2ce7920aace1))
* **customserver:** add custom event ingestion endpoint ([cfff179](https://github.com/gritzapp/gritz/commit/cfff179173359c9de17530a5b18aeb5373ddfb21))
* **eventrouter:** validate custom event types ([c39a853](https://github.com/gritzapp/gritz/commit/c39a8534179ebc5dc1bdcedede7360029ac4b2da))
* **store:** store org custom event types ([3e1e5e9](https://github.com/gritzapp/gritz/commit/3e1e5e9444350d45b821414426b7387f26ed97a0))
* **webui:** add custom event schemas tab ([2447913](https://github.com/gritzapp/gritz/commit/24479136e718cec44eb39f4cc6c4ed2d92293c54))
* **webui:** add dark mode with light/dark/system theme toggle ([e92948d](https://github.com/gritzapp/gritz/commit/e92948da4fb1acfbd253bfc62f0c32d376b5e9c3))
* **webui:** describe custom event attrs by their help text ([bc88bf4](https://github.com/gritzapp/gritz/commit/bc88bf4f0f5614a75e23801b10c50495a26773eb))
* **webui:** describe every field of the custom event JSON Schema ([4b11d96](https://github.com/gritzapp/gritz/commit/4b11d9624bc37a463f3fdc52d586be7711d2d413))
* **webui:** drop the type value from its JSON Schema description ([1aedd32](https://github.com/gritzapp/gritz/commit/1aedd32f4cd3d54c0f9a43d3b1158ade61ad84dc))
* **webui:** show a Dynatrace icon for Dynatrace links and events ([04e6d73](https://github.com/gritzapp/gritz/commit/04e6d7351d6d8570167006fc74d5c33e5337e42f))
* **webui:** show a JSON Schema per custom event type ([5932ff7](https://github.com/gritzapp/gritz/commit/5932ff74372d79c0a467e2332fc4eb557fa66a32))
* **webui:** show custom event webhook URL and example payload ([e7e487f](https://github.com/gritzapp/gritz/commit/e7e487fc052bd16e3cb8bb41738392f59600fb7f))


### Bug Fixes

* **runner:** stop the local driver's reaper removing its successor's pid file ([a777ec6](https://github.com/gritzapp/gritz/commit/a777ec6bedf77e66368470eb7fd41f1ac2a97503))
* **webui:** collapse nav labels to icons below lg so the bar fits on one row ([8c52fe0](https://github.com/gritzapp/gritz/commit/8c52fe01b5f601e14938b35b74b1ad54ba48d05b))


### Miscellaneous

* **apiauth:** rename RequireBearer to RequireBearerAuth ([1ef2d93](https://github.com/gritzapp/gritz/commit/1ef2d93ae30ed1cf47fb3b184895f261f82b3215))
* **api:** move the custom webhook URL to org settings ([51c5a85](https://github.com/gritzapp/gritz/commit/51c5a85301ec68faf6ea171c1f0846ad3744cf32))
* **apiserver:** name GetEventTypes registry ([14bb0ea](https://github.com/gritzapp/gritz/commit/14bb0ea335a8d7e3d62a28e430935b43489d44a0))
* **customserver:** add NewWebhookRequest for submitting envelopes ([52f5c74](https://github.com/gritzapp/gritz/commit/52f5c749067849567a5151dae4137a62d220d052))
* **customserver:** inline webhook handler test fixtures ([ca9695f](https://github.com/gritzapp/gritz/commit/ca9695f984fb0978ef7bb7e94acb7b005bb50e9a))
* **customserver:** look up custom types through the schema registry ([17e01d6](https://github.com/gritzapp/gritz/commit/17e01d648f146d4dc314d30e38dc9b20b70834af))
* **customserver:** unexport toInputEvent ([79b911e](https://github.com/gritzapp/gritz/commit/79b911e61009983069d3edf873e81bc1d5ba0522))
* **driverclient:** read the first request in stub Run handlers ([5fbe2d8](https://github.com/gritzapp/gritz/commit/5fbe2d8d6dc30fcf60d0ed5f5d632ba9e5ec0dbf))
* **e2e:** assert custom event outcome with whole-value compares ([9d46862](https://github.com/gritzapp/gritz/commit/9d4686215049c81c73cb5517e95236cb39e13bcf))
* **e2e:** compare whole events in event, lifecycle and link tests ([75718f6](https://github.com/gritzapp/gritz/commit/75718f6f54ae29aa22f20e52009b84eaf686666c))
* **e2e:** compare whole runner events in TestListRunnerEvents ([f3d955b](https://github.com/gritzapp/gritz/commit/f3d955b22cb6d1af7eefe52c7aad5397ae7d24b8))
* **e2e:** compare whole schedules and test-event responses ([21d17ad](https://github.com/gritzapp/gritz/commit/21d17adae721b2993848d781bbfc755a13df645d))
* **e2e:** compare whole tasks in task, runner, shell and wake tests ([cf5f716](https://github.com/gritzapp/gritz/commit/cf5f716e10b5c83e95895c995efba7f8f58f7ab7))
* **e2e:** compare whole values in log, org, key and token tests ([6adec7b](https://github.com/gritzapp/gritz/commit/6adec7b1227ee43b2b9e89cabf6c8699a08d67c8))
* **e2e:** inline custom event type in-use arrange ([aafc112](https://github.com/gritzapp/gritz/commit/aafc112505a3c4a7ad37c5d193589c5329e6080d))
* **e2e:** keep the id-assigned checks in TestCreateOrg and TestCreateKey ([28fc5e2](https://github.com/gritzapp/gritz/commit/28fc5e2be56caae1ccbdf0210ad32b974ca7b07a))
* **e2e:** post custom events through a harness webhook helper ([1c860ea](https://github.com/gritzapp/gritz/commit/1c860ea528b995338afffca5ec413723239f826d))
* **e2e:** project narrow task tests onto the fields they check ([1fc6c47](https://github.com/gritzapp/gritz/commit/1fc6c479ec27605fde8c31897a111386ca2a1fd8))
* **e2e:** project schedule and task compares to the fields under test ([c6db0bd](https://github.com/gritzapp/gritz/commit/c6db0bdc42dcab755a35c407dd48bb910d99e2e2))
* **e2e:** project task snapshots onto the state they drive ([751b53a](https://github.com/gritzapp/gritz/commit/751b53a89ea78629457d37aedca30698dba1346f))
* **e2e:** project the cancelled task to id and status ([e8a064d](https://github.com/gritzapp/gritz/commit/e8a064d76ddbfac06a4745b7dda681507762fb94))
* **e2e:** split custom event type in-use tests ([f8e5472](https://github.com/gritzapp/gritz/commit/f8e547215b30374cd7f58fe89f06d4e21d9fd6cf))
* **eventrouter:** inline custom event type fixtures ([3e77a80](https://github.com/gritzapp/gritz/commit/3e77a8062bf2ad33cd9527c8a3a85380ad1059c9))
* **eventrouter:** move event type schemas to model ([9eebb2f](https://github.com/gritzapp/gritz/commit/9eebb2f227e2ecd28aa871a630127d6b707d92bb))
* **eventrouter:** rename customNamePattern to customNameRe ([55f121c](https://github.com/gritzapp/gritz/commit/55f121c31cce827b68b5350fb27e984f66bf66fa))
* **eventrouter:** rename customNameRe to reCustomName ([c9e5af7](https://github.com/gritzapp/gritz/commit/c9e5af781ff4e3fb3068bb1936ab572b422d42d8))
* move custom external events proposal to implemented ([b4ee32d](https://github.com/gritzapp/gritz/commit/b4ee32d02c4934d4677ea29acf65f084b86c298d))
* **server:** inject customserver like the other integrations ([4d39bd3](https://github.com/gritzapp/gritz/commit/4d39bd39be98b82780ef210bbb8e28c207f198b4))
* **server:** register the custom webhook only when configured ([9ac7327](https://github.com/gritzapp/gritz/commit/9ac7327644d0468a688eda32c3f6be7fd844e7f3))
* **webui:** drop nested bordered boxes from the rule and event type forms ([ff013c8](https://github.com/gritzapp/gritz/commit/ff013c873fdb11f7fb247e44e31d4aaa06a6936a))
* **webui:** format routing-rules.ts ([78f340a](https://github.com/gritzapp/gritz/commit/78f340affa37a83d6ae174d3b10835bd661d1d57))
* **webui:** remove the legacy event type option from routing rules ([e541062](https://github.com/gritzapp/gritz/commit/e54106212a8a6ccc4d0441f65a6d28a17b83d229))
* **webui:** rewrap external source comment ([08414a2](https://github.com/gritzapp/gritz/commit/08414a2c8c3bfbfb8e57656db81baab685e72012))
* **webui:** run the Prettier check as part of pnpm lint ([edad768](https://github.com/gritzapp/gritz/commit/edad768ea1b543788e36c9745141c064f33ce0a1))
* **webui:** use a grid for custom event type attributes ([082e8b7](https://github.com/gritzapp/gritz/commit/082e8b74444f37fbd8224252da9f49757c3503fa))
* **webui:** use useTernaryDarkMode from usehooks-ts for the theme ([5b77cf5](https://github.com/gritzapp/gritz/commit/5b77cf5af751b0db62d241c076c3837652003243))

## [4.3.0](https://github.com/gritzapp/gritz/compare/v4.2.3...v4.3.0) (2026-11-06)


### Features

* **atlassian:** route Jira issue assignment events ([3859f3c](https://github.com/gritzapp/gritz/commit/3859f3cbe11a35477d398d9b472a7cd88a4cc7fa))


### Bug Fixes

* **apiauth:** reject token_type JWTs in VerifyAppToken ([1906617](https://github.com/gritzapp/gritz/commit/1906617250200abf55a74aa5b8a49bea9e7307bf))
* **atlassian:** reject webhooks to archived orgs instead of clearing their secret ([59d7df6](https://github.com/gritzapp/gritz/commit/59d7df6900bc299399e6d8d3e6efaf76442c4483))
* **auth:** reject API keys of archived orgs ([1985c6f](https://github.com/gritzapp/gritz/commit/1985c6f9bf8d08599d8eb318a93e21fb710f2741))
* **oauthflow:** resolve the org on refresh token grant ([34ea186](https://github.com/gritzapp/gritz/commit/34ea186c91be15667677ae4cf1dc47a92d0f2670))
* **org:** refuse DeleteOrg while the org has unarchived tasks ([2dd1740](https://github.com/gritzapp/gritz/commit/2dd174010dafb1569f6acda9e4aca2d21aedc323))
* **org:** tear down an org's work when it is deleted ([af12946](https://github.com/gritzapp/gritz/commit/af12946a4ab7f914207dd35fdd4ed4fd92b5b1f5))


### Miscellaneous

* **atlassian:** return webhook actor meta from toInputEvents ([1acf115](https://github.com/gritzapp/gritz/commit/1acf115da5f9121331c55ca58d04f05d325fa9f4))
* **e2e:** bind the harness server's URL with an unstarted test server ([d444cf4](https://github.com/gritzapp/gritz/commit/d444cf43eefe7b4ec7e9e07c470b5f529b6a27dc))
* **e2e:** deliver Atlassian webhooks through an h.Atlassian handle ([ea2feeb](https://github.com/gritzapp/gritz/commit/ea2feeb5c6e5dd7472acbed8d8c0642cf4bb84f4))
* **e2e:** replace h.Atlassian with an AtlassianWebhook wrapper ([e72c82e](https://github.com/gritzapp/gritz/commit/e72c82e4ed9f7c8abc14b79efb0abdb084f4d80f))
* **e2e:** send a typed payload through AtlassianWebhook.Send ([cac677f](https://github.com/gritzapp/gritz/commit/cac677fcca043920005a3f63c8b887c5ca651d0f))
* **e2e:** split DeleteOrg teardown test into one test per outcome ([9a6eeb2](https://github.com/gritzapp/gritz/commit/9a6eeb22fdf1b6ee2eff792eee28d82227f6ee87))
* **org:** check for unarchived tasks with an EXISTS query ([3d3cd43](https://github.com/gritzapp/gritz/commit/3d3cd43af10ed7de861e848a5dfab8d3679b1dbc))

## [4.2.3](https://github.com/gritzapp/gritz/compare/v4.2.2...v4.2.3) (2026-11-05)


### Bug Fixes

* **auth:** fall back to given and family name when OIDC omits name ([1b5edd8](https://github.com/gritzapp/gritz/commit/1b5edd8dd42ddc8fe8d96de046d39fc2c17212e0)), closes [#1977](https://github.com/gritzapp/gritz/issues/1977)

## [4.2.2](https://github.com/gritzapp/gritz/compare/v4.2.1...v4.2.2) (2026-11-04)


### Bug Fixes

* **auth:** keep login sessions in memory instead of the session cookie ([c4dd46b](https://github.com/gritzapp/gritz/commit/c4dd46b678ca3f4bd734a55a7f9fb56acfa515cb)), closes [#1973](https://github.com/gritzapp/gritz/issues/1973)

## [4.2.1](https://github.com/gritzapp/gritz/compare/v4.2.0...v4.2.1) (2026-11-04)


### Bug Fixes

* **auth:** make skipping the nonce check opt-in ([e37dde5](https://github.com/gritzapp/gritz/commit/e37dde59dfd96c4aeda1d6dce09b13240ca264dc))
* **auth:** skip the ID token nonce check on login ([162d3cd](https://github.com/gritzapp/gritz/commit/162d3cdebfb66781e087ee22f77a001ee4935868)), closes [#1969](https://github.com/gritzapp/gritz/issues/1969)
* **server:** keep database credentials out of the logs ([00520f3](https://github.com/gritzapp/gritz/commit/00520f3e089d1c25e2ca84a66175add86d3825f1)), closes [#1968](https://github.com/gritzapp/gritz/issues/1968)


### Miscellaneous

* **store:** drop the invalid database URL test ([51a2c3b](https://github.com/gritzapp/gritz/commit/51a2c3b0fcd7917757c74256363917b209ea5999))

## [4.2.0](https://github.com/gritzapp/gritz/compare/v4.1.0...v4.2.0) (2026-11-04)


### Features

* **server:** add /healthz endpoint that pings the database ([5881557](https://github.com/gritzapp/gritz/commit/5881557a5b8c472a8e96c1b77cdb9f6f3a6b9940)), closes [#1962](https://github.com/gritzapp/gritz/issues/1962)


### Bug Fixes

* **server:** ignore the healthz write error explicitly ([eb6ca45](https://github.com/gritzapp/gritz/commit/eb6ca45fd7197e51beb484bf89fd11ee8995a4a2))

## [4.1.0](https://github.com/gritzapp/gritz/compare/v4.0.1...v4.1.0) (2026-11-04)


### Features

* **auth:** configurable OIDC scopes and end-session URL ([4aa0285](https://github.com/gritzapp/gritz/commit/4aa0285599aff832c7c40c979fd0064de8c5f3c0))
* **lambdamicrovm:** default max_duration_seconds to 8 hours ([ea9cbd3](https://github.com/gritzapp/gritz/commit/ea9cbd3b2e8493b014c877438d8340e9dbb85eb1))


### Miscellaneous

* **auth:** drop the Cognito comment on the scopes flag ([080a78b](https://github.com/gritzapp/gritz/commit/080a78bde15092d8bf7fe2230ecea2db9e99af16))
* **auth:** drop the end-session URL override ([4747755](https://github.com/gritzapp/gritz/commit/4747755dc3fafadd4617eb7b155ac05551e21df8))
* **auth:** rename the scopes flag to auth-scopes ([514aa2f](https://github.com/gritzapp/gritz/commit/514aa2f209d1e6369f43c4c5c53c75ae6e6f08dc))

## [4.0.1](https://github.com/gritzapp/gritz/compare/v4.0.0...v4.0.1) (2026-11-03)


### Miscellaneous

* update Go to 1.27.3 ([5127287](https://github.com/gritzapp/gritz/commit/5127287e1b27cc132f0e0fdfaf4c136ab793e8e9))

## [4.0.0](https://github.com/gritzapp/gritz/compare/v3.14.0...v4.0.0) (2026-11-02)


### ⚠ BREAKING CHANGES

* **api:** a ListEventsByTask request without page_size or page_token returns only the newest page (default 50 events) instead of the whole stream. Clients that need every event must page.

### Features

* **agent:** add the puppet agent ([60958e7](https://github.com/gritzapp/gritz/commit/60958e780f5d022ddf742f980e174d93a157da8b))
* carry the task's workspace in command events ([bfe62d4](https://github.com/gritzapp/gritz/commit/bfe62d46bec82a2bd1ee8f8cd4af0f5cc9dbbd7d))
* **diagrams:** add playback controls to the published diagram pages ([ad661e7](https://github.com/gritzapp/gritz/commit/ad661e7f67dc05f585477b89edc64e4193ad76c0))
* **docker:** speak h2c to the driver server ([0ad0fdd](https://github.com/gritzapp/gritz/commit/0ad0fdd1a2fe31d80c5f93d7327fda1ca572a855))
* **firefox-ext:** add Firefox extension to start tasks from GitHub code view ([0eb5680](https://github.com/gritzapp/gritz/commit/0eb5680aedf2d123cf6b5dcd442052b2100c8d6e))
* **gritzclient:** add a ListRunnerEvents page walker ([c1c2e67](https://github.com/gritzapp/gritz/commit/c1c2e67437b1147f8363d4dfcfab5b655b0ad522))
* **lambdamicrovm:** force HTTP/2 to the driver through the proxy ([046a717](https://github.com/gritzapp/gritz/commit/046a717314619088e070b090300b0e0fdb8a72d4))
* **lambdamicrovm:** run an image script on the validate hook ([a690f14](https://github.com/gritzapp/gritz/commit/a690f1453030f1c13df9e34ba8763f21937fac55))
* **runner:** add RunLoop and drive ([d01f6f7](https://github.com/gritzapp/gritz/commit/d01f6f7193cd775665fd7e9eff4a387b2848f2b0))
* **runner:** add the local sandbox backend ([541374d](https://github.com/gritzapp/gritz/commit/541374d646ff4ef8cbb42bfee4a8e88da15312f0))
* **runner:** driver acts on commands ([c42f9ed](https://github.com/gritzapp/gritz/commit/c42f9edf7fe6e7506b7b9f4bcf762cd4a2478e3f))
* **runner:** driver event file and bidi Run stream ([9c4d73e](https://github.com/gritzapp/gritz/commit/9c4d73eb28dfec369ea75ef4b70c74c3c9a59c58))
* **runner:** keep runner events in runnerstore ([bee778e](https://github.com/gritzapp/gritz/commit/bee778e7b857051c31eae8050a9776cb7075303c))
* **runner:** keep sandbox records in runnerstore ([872dfe0](https://github.com/gritzapp/gritz/commit/872dfe0e07e652043102a051e724d97f4a0d6717))
* **runner:** render the agent prompt from the event file ([c90faad](https://github.com/gritzapp/gritz/commit/c90faadd2789a5a0dbf98d91f46496892425bd60))
* **runner:** replace Poll with a follower per task ([677a80d](https://github.com/gritzapp/gritz/commit/677a80d7ab643e08b903e5d6d3269be4927584cc))
* **runner:** replicate the runner's event log alongside the TaskManager ([7e424c9](https://github.com/gritzapp/gritz/commit/7e424c9da289d33dede981c3e70a77dae8625182))
* **runnerstore:** add the runner's SQLite event replica store ([ef4ba26](https://github.com/gritzapp/gritz/commit/ef4ba261db062f9f69930fd9ecb7518dccec24b8))
* **runnerstore:** project task archive state into a tasks table ([6061408](https://github.com/gritzapp/gritz/commit/60614088f6feaf9cc4e57081b505beebdde02abd))
* **store:** record the inserting transaction's xid on events ([40ded65](https://github.com/gritzapp/gritz/commit/40ded6558d79a8add0f3f88e8ddbfb75022eb4a7))
* **store:** write a command event whenever a task's command changes ([8e5f7f5](https://github.com/gritzapp/gritz/commit/8e5f7f57834c8715acb01bbf564c5e1195a71ddf))
* **taskevents:** replicate the runner's event log into per-task streams ([0f4234b](https://github.com/gritzapp/gritz/commit/0f4234b61d31c1a3b82d86bdde3eaa2550267f88))


### Bug Fixes

* **server:** write a command event when a pending start moves to the next run ([2a63f71](https://github.com/gritzapp/gritz/commit/2a63f7184743f349e459af0e7a8e8e2d70eed569))
* **sqlite:** set busy_timeout before the other pragmas ([fde03b5](https://github.com/gritzapp/gritz/commit/fde03b566d4df617e858936754fc852d82e0ba17))


### Miscellaneous

* add CodeView and stepper for motion canvas code walkthroughs ([0c63300](https://github.com/gritzapp/gritz/commit/0c6330007d8ab0ddcbd9ca963eebb5708e8b1164))
* add Go style guidance on slice pre-allocation ([39964e1](https://github.com/gritzapp/gritz/commit/39964e185cdbae2d3dc5dbd1344c5497422ffd76))
* add motion canvas diagram of the runner event replica ([52cba18](https://github.com/gritzapp/gritz/commit/52cba18db848998244a0371a2dda7cd0514de493))
* **agent:** move the puppet into its own package with a server side ([55fa062](https://github.com/gritzapp/gritz/commit/55fa062ad452749e3908f4c87e6c9fa177c78301))
* **api:** drop the unpaged ListEventsByTask path ([861cb5e](https://github.com/gritzapp/gritz/commit/861cb5eb0450c06c09ea000b80d698a1ba6536ca))
* **apiserver:** archive the draft directly in the archived gating tests ([584f9c1](https://github.com/gritzapp/gritz/commit/584f9c188e0a8036492c69de9b7b6a36d4338f77))
* **apiserver:** convert runner events with model.ProtoMap ([51ee084](https://github.com/gritzapp/gritz/commit/51ee08454de932e1aa98b1f1a8eb6c368036669b))
* **apiserver:** format each authscope.New argument on its own line ([760db6d](https://github.com/gritzapp/gritz/commit/760db6da27c83f0c353fb11835bc6a7232e49b1c))
* **apiserver:** format each scope on its own line in archived gating tests ([5db06c8](https://github.com/gritzapp/gritz/commit/5db06c8b15d0a8a85518480d8ef92f8811a45b2e))
* **apiserver:** inline createCtx ([162797b](https://github.com/gritzapp/gritz/commit/162797bb2df5588aa53abd833388d20d58946026))
* **apiserver:** port taskscope tests onto the e2e harness ([1a2af94](https://github.com/gritzapp/gritz/commit/1a2af94876b4a6720ea7742121513748937396c9))
* **apiserver:** port the remaining apiserver tests onto the e2e harness ([7e7974f](https://github.com/gritzapp/gritz/commit/7e7974f6f4b69f75b47735e0ff51cd10a925cb4b))
* **apiserver:** snapshot the task with Clone before command changes ([07fdb87](https://github.com/gritzapp/gritz/commit/07fdb872407f9dbf44e1efd17318e1b03aafd53a))
* break long struct literals across lines ([9856278](https://github.com/gritzapp/gritz/commit/985627803b1839f3c2776c1299010b570f1e900e))
* **diagrams:** ignore motion canvas meta files ([abf42c3](https://github.com/gritzapp/gritz/commit/abf42c32d59d418ac7020fd7d919c02c5203bd7a))
* document step pauses and link waypoints in the motioncanvas skill ([8a1cb45](https://github.com/gritzapp/gritz/commit/8a1cb45c467fc9ab6602138b16f36b8dad7f0585))
* **driverserver:** check TestRun_Restart's dials once the run is idle ([f236287](https://github.com/gritzapp/gritz/commit/f23628725b2b367a5bdaef9c343475e533345df9))
* **driverserver:** replace driver path options with PrefixPath ([8d1ecbf](https://github.com/gritzapp/gritz/commit/8d1ecbf07734356607f4c24cd6549e711df2767a))
* drop append pre-allocations for small slices ([9f266e9](https://github.com/gritzapp/gritz/commit/9f266e9d19b4b283f8964bee8fc52116efa53a06))
* drop backwards compatibility as a design concern ([36eb02d](https://github.com/gritzapp/gritz/commit/36eb02d2ad60978ff79b4cb9bb592df9305ca133))
* drop the CommandPayload.workspace comment ([0830c1c](https://github.com/gritzapp/gritz/commit/0830c1c591bc11980f6d0fec677de3cc622e4833))
* **e2e:** add agent error, setup command and env scenarios ([0fb1a92](https://github.com/gritzapp/gritz/commit/0fb1a92c6d2e221c13aa0332c9aee22e8cb7abd9))
* **e2e:** add backend mocks and fault scenarios ([dd19009](https://github.com/gritzapp/gritz/commit/dd19009befc5138372ea34d517e9c797f9ff54b8))
* **e2e:** add cancel and restart scenarios ([dc16794](https://github.com/gritzapp/gritz/commit/dc16794b25480cc7a7f6334e5829a7abf363acb6))
* **e2e:** add CloseRunStream and replace the reattach unit test ([425502e](https://github.com/gritzapp/gritz/commit/425502eb1bcb5131b5fd094de2633bf7f35cb19d)), closes [#1930](https://github.com/gritzapp/gritz/issues/1930)
* **e2e:** add e2e.Server and port four apiserver tests onto it ([75bfd90](https://github.com/gritzapp/gritz/commit/75bfd90bc429484a5ca38b332c8cff6e8bb47a7f))
* **e2e:** add Org setup helpers and use them in the ported tests ([e586a78](https://github.com/gritzapp/gritz/commit/e586a7892db71409e016e4030d874a99c44e3dc7))
* **e2e:** add pending-start cancel, concurrency and archive scenarios ([f1dd6c9](https://github.com/gritzapp/gritz/commit/f1dd6c986b582dbd8c11233a5cf6b585a8c18541))
* **e2e:** add runner restart scenarios ([bc678ca](https://github.com/gritzapp/gritz/commit/bc678ca48bde612a957953edbc5dfd08037e5578))
* **e2e:** add the harness runner, backend and agent, and TestStart ([8a82770](https://github.com/gritzapp/gritz/commit/8a827701b58c555e89ce47d6874ade1170951ee2))
* **e2e:** add wake scenarios ([2dfa0f8](https://github.com/gritzapp/gritz/commit/2dfa0f8433aee1ce439fc29f6c91aa51233c6e41))
* **e2e:** assert the reason a vanished sandbox's run failed ([62cfc50](https://github.com/gritzapp/gritz/commit/62cfc50492e9a8324e21ed3d01784aa676240005)), closes [#1930](https://github.com/gritzapp/gritz/issues/1930)
* **e2e:** break mock funcs onto their own lines ([cec95e7](https://github.com/gritzapp/gritz/commit/cec95e7f2fb067a5e37eb6696a949100d859ddb6))
* **e2e:** carry the creating RPC's response on Task and Key ([4ef26b5](https://github.com/gritzapp/gritz/commit/4ef26b556c47d519e3b034ce54e629f81efd8f49))
* **e2e:** cover a sandbox that vanished while suspended ([ed4b051](https://github.com/gritzapp/gritz/commit/ed4b0513739cd6e1b8d1c162e6050aa5e38c07d9)), closes [#1930](https://github.com/gritzapp/gritz/issues/1930)
* **e2e:** cover archive at load, destroy retry and a vanished sandbox ([8fd3361](https://github.com/gritzapp/gritz/commit/8fd3361b113ef237cf1cc9519ec0ec17a0f5e0b2)), closes [#1930](https://github.com/gritzapp/gritz/issues/1930)
* **e2e:** cover Load's lost-run backstop with a scenario ([760e1de](https://github.com/gritzapp/gritz/commit/760e1de1ec31bd16a4e6243484db9bce8fa4ffba)), closes [#1930](https://github.com/gritzapp/gritz/issues/1930)
* **e2e:** cover the runner's own stopped report with restart scenarios ([77c32d8](https://github.com/gritzapp/gritz/commit/77c32d822c4d17bb6a7d255b8939e5eccce6cd4e)), closes [#1930](https://github.com/gritzapp/gritz/issues/1930)
* **e2e:** create started tasks and add Task.Update ([3da3297](https://github.com/gritzapp/gritz/commit/3da3297133f9a02c83bd7e85bc6b54d6822f1cdb))
* **e2e:** drop the backend mock harness tests ([d7b2b62](https://github.com/gritzapp/gritz/commit/d7b2b625960964892d850462121c6c0a1ca14311))
* **e2e:** export the default runner and workspace, split archived gating ([2a2ecfa](https://github.com/gritzapp/gritz/commit/2a2ecfa7bcda48f29150495a0fad677ce2e5f4dc))
* **e2e:** fail newRunner's wait at once when ListWorkspaces fails ([e01e4f7](https://github.com/gritzapp/gritz/commit/e01e4f79724fd71b190156bc995cae194079494d))
* **e2e:** make org users explicit and add members through the RPC ([92595a3](https://github.com/gritzapp/gritz/commit/92595a32e4ec450decdf2bc1314106f5d6bdd635))
* **e2e:** move harness tests into internal/e2e/api and internal/e2e/scenario ([00962ff](https://github.com/gritzapp/gritz/commit/00962ffbad517f87e565587095e8c0c1e4f6f7e5))
* **e2e:** move ReadFile onto the backend ([f52b217](https://github.com/gritzapp/gritz/commit/f52b217f1f8bab31a1c8c2f54014bfdd4283bd84))
* **e2e:** narrow the change to the harness ([815121e](https://github.com/gritzapp/gritz/commit/815121eb6fd085d02d70605f78cd679189cbe03a))
* **e2e:** read sandbox files with Backend.ReadFile ([65e2789](https://github.com/gritzapp/gritz/commit/65e278907b5facdf75965ad9c4c7db8552030706))
* **e2e:** replace TestTaskManagerLoad with restart scenarios ([0b69f2d](https://github.com/gritzapp/gritz/commit/0b69f2dd5f030837b4b5be90bea5657b06f05418)), closes [#1930](https://github.com/gritzapp/gritz/issues/1930)
* **e2e:** replace TestTaskManagerRunLoop_BootFails with a restart ([f193233](https://github.com/gritzapp/gritz/commit/f1932338c3478cc61587f0c4ab89d8802b28b849)), closes [#1930](https://github.com/gritzapp/gritz/issues/1930)
* **e2e:** replace TestTaskRunnerRestore with a completed-task restart ([f730093](https://github.com/gritzapp/gritz/commit/f730093c5b82f0a9ff7503cb437e04da9dfe7434)), closes [#1930](https://github.com/gritzapp/gritz/issues/1930)
* **e2e:** replace TestTaskRunnerRunLoop_NothingToRun with a restart ([18a26c2](https://github.com/gritzapp/gritz/commit/18a26c227183f6e6e6f132ec8591c0a72e1bbc52)), closes [#1930](https://github.com/gritzapp/gritz/issues/1930)
* **e2e:** return a TaskToken wrapper from CreateTaskToken ([56fafb8](https://github.com/gritzapp/gritz/commit/56fafb873f3fed3c2ca3790f8961e3b2eec76409))
* **e2e:** split TestSandboxFails into create and boot tests ([080d770](https://github.com/gritzapp/gritz/commit/080d77034727cf1e4fb3e7f6a7e83eefe2c12659))
* **e2e:** split the harness into Server and Org ([760c171](https://github.com/gritzapp/gritz/commit/760c171a9aea76a66cca3550818e5f6d17cf9f1c))
* **e2e:** take RPC requests in the Org shorthand methods ([989a209](https://github.com/gritzapp/gritz/commit/989a20969c58ea068efc834cc59bd4652db1ad97))
* **e2e:** wait on submitted runner events and use testx helpers ([a22e1a2](https://github.com/gritzapp/gritz/commit/a22e1a296b9c3d162481cf8b64e66e1176827e94))
* **e2e:** write down the harness rules ([8bab9fa](https://github.com/gritzapp/gritz/commit/8bab9fa1deccbfff8f95042ad47912680fe5bbe0))
* **eventrouter:** drop the created task's command payload assertion ([82efc37](https://github.com/gritzapp/gritz/commit/82efc376966b9e3dd6ea952eb3451e33f6c52014))
* **eventrouter:** expect the command event in the created task's stream ([19867dd](https://github.com/gritzapp/gritz/commit/19867dd360fad7118f67a8060e6c5628a120a8ce))
* give the test and lint jobs separate setup-go caches ([0151514](https://github.com/gritzapp/gritz/commit/01515141239a3e5b4eab45b01d88a2be6fac391b))
* **gritzclient:** inline the ListAllEventsByTask page size ([677479b](https://github.com/gritzapp/gritz/commit/677479b39524325de6d0a88b803b09bf809df9e0))
* **gritzclient:** take Client in ListAllEventsByTask ([fc117e2](https://github.com/gritzapp/gritz/commit/fc117e2d478f6ca3dfed922cd9b309a93937fb5d))
* inline the shared pool's connection cap ([59c1fd8](https://github.com/gritzapp/gritz/commit/59c1fd873622bae3e8a497c5a3d2c2a1bed292c7))
* **lambdamicrovm:** drop redundant force-h2 comment ([e41ab9f](https://github.com/gritzapp/gritz/commit/e41ab9f1d6dddea1fc9f9b60289edfa8698b9b20))
* **model:** compare a new task's command event with the zero task ([512ee48](https://github.com/gritzapp/gritz/commit/512ee48727eee290eafd57e3f1a45e97d440312c))
* **model:** drop EventCursor unit tests covered by ListRunnerEvents tests ([4871031](https://github.com/gritzapp/gritz/commit/4871031074a97b67a7d73598c0d0f231e74bf2c2))
* **model:** make EventCursor.Encode infallible ([c315674](https://github.com/gritzapp/gritz/commit/c3156749bfca7bbbbe90c5c1038907ed6d00906a))
* **model:** move EventCursor and its encoding into model ([0a86be7](https://github.com/gritzapp/gritz/commit/0a86be777362554a6b452ce0a238192f2af78e9a))
* **model:** take the previous task in CommandEvent ([b1fbdd4](https://github.com/gritzapp/gritz/commit/b1fbdd47bdf65303b3fd6d2605abc491d5684cc7))
* narrow mise test to given packages, refresh testing skill helpers ([ae7b005](https://github.com/gritzapp/gritz/commit/ae7b0051484fc1dbdf560bdc352a152d152199b5))
* **pagination:** add v2 package with List, History and Stream ([509fcd0](https://github.com/gritzapp/gritz/commit/509fcd0a9f350b1a39692ee60409a33df4af7b34))
* **pagination:** move callers onto pagination/v2 ([044d6f3](https://github.com/gritzapp/gritz/commit/044d6f33ce4d9a1feaeb62d534da8ea459125b07))
* **pagination:** replace the original package with v2 ([c2c35aa](https://github.com/gritzapp/gritz/commit/c2c35aa13e64f4ae7f60bfab2caa5cb1ed707c8a))
* **pagination:** split into List, History and Stream ([9c32c2f](https://github.com/gritzapp/gritz/commit/9c32c2f870e369130dda66ced4b4f868a96112ed))
* pause diagrams at each caption step ([823c5be](https://github.com/gritzapp/gritz/commit/823c5bec95d9a7cda182fa376b55d791b57a5cf4))
* prefer invariant assertions over handling impossible call orders ([27e425a](https://github.com/gritzapp/gritz/commit/27e425aefc474c6b336f1a672a558aa2e9df5a92))
* **proposals:** reject generic-shim draft ([426b110](https://github.com/gritzapp/gritz/commit/426b1100f85b6180291769882987a46af90205dc))
* publish motion canvas diagrams to GitHub Pages ([6bbe9dd](https://github.com/gritzapp/gritz/commit/6bbe9dd16f6946e639b39e5c1fe3d633bbd25b63))
* raise the test Postgres max_connections to 1000 ([3b96537](https://github.com/gritzapp/gritz/commit/3b965371b506d26c9c1e082b8792f30cbe656287))
* **runner:** add a stub driver to testrunner ([cbe6f8f](https://github.com/gritzapp/gritz/commit/cbe6f8f872703814ba65c241d8ffae0f5eb477b9))
* **runner:** add fake backend controls ([92757d4](https://github.com/gritzapp/gritz/commit/92757d474cb18a8a1a43fae0727397d68905a1c7))
* **runner:** add fake backend driver hookup ([982e92a](https://github.com/gritzapp/gritz/commit/982e92a99041d65a18e0df6e103b32f7c5879687))
* **runner:** add fake backend state machine ([784e65f](https://github.com/gritzapp/gritz/commit/784e65f91feed16f66d4f22e127d739f13e4fc67))
* **runner:** add testrunner test utilities ([01c14c8](https://github.com/gritzapp/gritz/commit/01c14c885bd3c2bc95e43dd606eb297353ce0752))
* **runner:** adopt Load's records through TaskRunner.Restore ([373270e](https://github.com/gritzapp/gritz/commit/373270ea526020efcc78ba02c6b59492e62e8a52))
* **runner:** assert Prune through the fake's sandboxes, not the registry ([e97e9c9](https://github.com/gritzapp/gritz/commit/e97e9c95e1a40ea31e35e53945d5a7d7aadc804b))
* **runner:** check Load counts a reattached run's slot ([f99ed0a](https://github.com/gritzapp/gritz/commit/f99ed0a0da408b912c9d4faecb9c52ffecae92c7)), closes [#1930](https://github.com/gritzapp/gritz/issues/1930)
* **runner:** configure TaskRunner through TaskRunnerOptions ([984ea37](https://github.com/gritzapp/gritz/commit/984ea37427db1b731d2bcc9fce924768baeb63a7))
* **runner:** count Run calls and model driver readiness in the fake ([93854a1](https://github.com/gritzapp/gritz/commit/93854a1ba6e7ca5e722dceac98898a3b841f12c9))
* **runner:** create the sandbox in TaskRunner.Start ([10c2e34](https://github.com/gritzapp/gritz/commit/10c2e3437f3f290456a11fd4e549149befe2d601))
* **runner:** delete backend/fake and testrunner ([a49c420](https://github.com/gritzapp/gritz/commit/a49c420df2248c7d05e0c59bc21f5bb2c89256e5)), closes [#1930](https://github.com/gritzapp/gritz/issues/1930)
* **runner:** delete tests the e2e scenarios cover ([f511950](https://github.com/gritzapp/gritz/commit/f511950d6e12244f036ffa86d2d395fabd1e14e7))
* **runner:** don't destroy a sandbox under a claimed run ([41bea68](https://github.com/gritzapp/gritz/commit/41bea68d5039c70749fc10dc8224dae18bf707ce))
* **runner:** don't require NewDriver's run to still be running ([8fe77b9](https://github.com/gritzapp/gritz/commit/8fe77b922646139447459c8353c4e8a096e5e532))
* **runner:** drop drive's reopen for a start that raced Idle ([139b8b1](https://github.com/gritzapp/gritz/commit/139b8b1a721eac58b08c642bdd36a15767c9312c)), closes [#1930](https://github.com/gritzapp/gritz/issues/1930)
* **runner:** drop legacy sandbox handle cases ([8ec6ca1](https://github.com/gritzapp/gritz/commit/8ec6ca18594a1650adfb88273a8448c2251d6bd1))
* **runner:** drop legacy sandbox record cases ([b97704e](https://github.com/gritzapp/gritz/commit/b97704e9907badbe934fdfc303ae3ee5b7641399))
* **runner:** drop registry assertions from the runner tests ([a21c901](https://github.com/gritzapp/gritz/commit/a21c901db8b1e775a22b1124229a42a67605a6bf))
* **runner:** drop the sandbox status check from attach ([febea78](https://github.com/gritzapp/gritz/commit/febea782db8067659989607ffddc8b9a5b345f4a))
* **runner:** drop the stub driver tests ([8cda1b6](https://github.com/gritzapp/gritz/commit/8cda1b6fdad30b7e66ad9cb514edd04cad4fe24c))
* **runner:** drop unused runErr helper ([801fd39](https://github.com/gritzapp/gritz/commit/801fd394200a470907fc5d96902d106c16e24195))
* **runner:** export ErrRunning and add TaskManager.Wait ([c8c4e01](https://github.com/gritzapp/gritz/commit/c8c4e015bd45f2938845a299fec6527f827100f0))
* **runner:** expose TaskManager.Runner in place of its wrappers ([1965613](https://github.com/gritzapp/gritz/commit/1965613af79c56d054a2e33be564e6469bfe69f0))
* **runner:** extract TaskManager command handlers from Poll ([dc2685e](https://github.com/gritzapp/gritz/commit/dc2685ef3f5ab932d70fcb96473e6b8a30c11d13))
* **runner:** extract the driver Executor from driverserver ([1844f5a](https://github.com/gritzapp/gritz/commit/1844f5a13191fa3555a89d009dd678644c5553c9))
* **runner:** feed task followers from TaskChange ([88b59c2](https://github.com/gritzapp/gritz/commit/88b59c28e718a8f97875471c582ec321d3f70233))
* **runner:** give the fake RunEnv and recorded run specs ([66f90eb](https://github.com/gritzapp/gritz/commit/66f90eb4d2336e49a33992443b33cb43812e1fb4))
* **runner:** gofmt the fake backend ([8bcba4b](https://github.com/gritzapp/gritz/commit/8bcba4b89cd89fcb81374fca58c12bb5a72fa2c0))
* **runner:** inline the outbox test's store ([eb186f5](https://github.com/gritzapp/gritz/commit/eb186f5f79d9c0c6a27d7f88009a451e3e0a81fe))
* **runner:** inline the spec input into each buildSpecs test ([8c9e332](https://github.com/gritzapp/gritz/commit/8c9e332962beb98b1e907c3ce44c14280f33b7d3))
* **runner:** keep the TaskRunner once its sandbox is gone ([ef78eda](https://github.com/gritzapp/gritz/commit/ef78eda37a91256e83943c7d254a4e72ca64d911))
* **runner:** make BinaryPath a Backend method ([0db6b2f](https://github.com/gritzapp/gritz/commit/0db6b2f94dbac8b7676b9cab6088869e76b98baf))
* **runner:** merge the fatal write tests onto mocks ([5d51027](https://github.com/gritzapp/gritz/commit/5d51027f71aefca9bbe116530db7ff7d81ba427a)), closes [#1930](https://github.com/gritzapp/gritz/issues/1930)
* **runner:** move spec copy to backend.Spec.Clone ([f538edd](https://github.com/gritzapp/gritz/commit/f538edd9237b179bb2ed4b9c7183c9d7fa05cc48))
* **runner:** move spec, taskevents and outbox tests off testrunner ([2fa7505](https://github.com/gritzapp/gritz/commit/2fa7505373e6362d21ee3f8e42339895b69dd843)), closes [#1930](https://github.com/gritzapp/gritz/issues/1930)
* **runner:** move TaskManager start/stop tests to runner_test ([7a40460](https://github.com/gritzapp/gritz/commit/7a40460ac95970b5b6e9e9ec1cf390afec1a698b))
* **runner:** move TaskRunner tests to runner_test on the fake backend ([711d7ab](https://github.com/gritzapp/gritz/commit/711d7ab89cd8ceafcd6cb584b4007ad61c61df18))
* **runner:** move the poll loop into TaskManager.Run ([8b8c1b9](https://github.com/gritzapp/gritz/commit/8b8c1b94545e98271af7b8736e8d426db39a87d6))
* **runner:** move the remaining TaskManager tests to runner_test ([991261f](https://github.com/gritzapp/gritz/commit/991261fed8bb6ebe687ad92ce9c24f71fcaca045))
* **runner:** move the runner's wiring into runner.Serve ([4d4c74f](https://github.com/gritzapp/gritz/commit/4d4c74f604f468eed4bd25c7c9b2ee176f6d25a4))
* **runner:** move the task follower loop into TaskRunner ([252838e](https://github.com/gritzapp/gritz/commit/252838e58accb7f079f1905c47bae2ae3bf490ce))
* **runner:** panic on a local backend without root or binary ([3f44674](https://github.com/gritzapp/gritz/commit/3f4467476ced54f58740494aa5a3280acbb19d51))
* **runner:** reach the fake's drivers through a wrapped client ([7e844af](https://github.com/gritzapp/gritz/commit/7e844af2b4957c8c2f93c6f8f4166f68b50d9358))
* **runner:** remove --state-dir ([b9244d6](https://github.com/gritzapp/gritz/commit/b9244d673276fc7a2fa3931cb595066ef37cf5f0))
* **runner:** remove intermediate variable ([aabd6a8](https://github.com/gritzapp/gritz/commit/aabd6a8923b26120cef874c9e19a4b7c6da4c95f))
* **runner:** rename park to suspend ([0bd9fc7](https://github.com/gritzapp/gritz/commit/0bd9fc74a3acd2c512e34a7876e0c95cccf78dc5))
* **runner:** rename sandbox & status variables ([ad565a7](https://github.com/gritzapp/gritz/commit/ad565a7855ba00ae0074d38420269d1bd61f8e09))
* **runner:** rename sandbox Start to Boot ([3aae118](https://github.com/gritzapp/gritz/commit/3aae118cc7310a0e7e78109aa37ebee33efcb26f))
* **runner:** rename the local sandbox's driver method to pid ([532ac99](https://github.com/gritzapp/gritz/commit/532ac9923ae55520bb2d75fe2bae7bbd5f11b099))
* **runner:** replace the TaskRunnerOptions template with a NewTaskRunner option ([3191815](https://github.com/gritzapp/gritz/commit/3191815473e4b7afb36897a015f8b365ec196e20)), closes [#1777](https://github.com/gritzapp/gritz/issues/1777)
* **runner:** report TaskRunner events through a channel ([033857c](https://github.com/gritzapp/gritz/commit/033857cc328f341ba15f000a80c8b99ffd831a98))
* **runner:** shorten --state-db usage ([9775efd](https://github.com/gritzapp/gritz/commit/9775efd7147b909aa18f856ec5e0c21f0311a94c))
* **runner:** start Run goroutines with WaitGroup.Go ([0498051](https://github.com/gritzapp/gritz/commit/0498051ed0129e7d9c4eb9fddf29ef74610f98af))
* **runnerstore:** build TaskChanges from the page ([3d25722](https://github.com/gritzapp/gritz/commit/3d2572295a23b7903956207a14d5543e4fd31411))
* **runnerstore:** compute task changes in a database-free type ([0485dd6](https://github.com/gritzapp/gritz/commit/0485dd606f094bb4875e50083b000b768d296ecb))
* **runnerstore:** drop the events type column ([f624b9c](https://github.com/gritzapp/gritz/commit/f624b9cbf3420650e88108d8c83b5a391ec07d5d))
* **runnerstore:** drop the schema golden ([2af6c2c](https://github.com/gritzapp/gritz/commit/2af6c2cadfcff362cf262f204a5c9757ed4b5b4c))
* **runnerstore:** export TaskChanges and test it externally ([cc4fbbb](https://github.com/gritzapp/gritz/commit/cc4fbbbb93564f977baabd0138892ef91b8e48a2))
* **runnerstore:** inline openStore ([03b4cbe](https://github.com/gritzapp/gritz/commit/03b4cbeb5b76e193da3b833b62a1e6f64d45c787))
* **runnerstore:** inline sandboxRecord ([ef4082e](https://github.com/gritzapp/gritz/commit/ef4082e84ebe2902f262d56e97affa0dd3b35124))
* **runnerstore:** inline the TaskChange conversion ([a6c688a](https://github.com/gritzapp/gritz/commit/a6c688aa18aabfc6e6359c6e47692e036c819500))
* **runnerstore:** make TaskChanges a plain function ([78e4c9c](https://github.com/gritzapp/gritz/commit/78e4c9cc9292dde2cc6ad13120e49c9d3c24c74a))
* **runnerstore:** make tasks.archived nullable ([4dd45e2](https://github.com/gritzapp/gritz/commit/4dd45e28df80165fbb05b7ea7bb2ae0234afba68))
* **runnerstore:** project tasks without reading their stored state ([6dffe63](https://github.com/gritzapp/gritz/commit/6dffe6330a89766db65c3b9f8023f240c3ed5e2f))
* **runnerstore:** read a task's events after an id in one query ([472220d](https://github.com/gritzapp/gritz/commit/472220d7d799e9eb75aff9a3047c417230731ddd))
* **runnerstore:** reflow the EventReplicationCursor comment ([c78e718](https://github.com/gritzapp/gritz/commit/c78e7185b30558308783d37b3406677a8f723198))
* **runnerstore:** rename Cursor to EventCursor ([9e8846a](https://github.com/gritzapp/gritz/commit/9e8846aae3bc38adfdee40e54f10ea80a43ac0d8))
* **runnerstore:** rename EventCursor to EventReplicationCursor ([8b27e5f](https://github.com/gritzapp/gritz/commit/8b27e5f51dedfc0c3b79cdc468e6a6738b00eb2f))
* **runnerstore:** upsert command and archive state per task ([b6228ee](https://github.com/gritzapp/gritz/commit/b6228ee92cf828eae5f4f198beefa88a75e7a86a))
* **runner:** update tests for renamed fields ([5471d20](https://github.com/gritzapp/gritz/commit/5471d2079e2d2f7e792e90bde8a69420e4572372))
* **runner:** wait for the TaskManagerStart container to exit ([d710ef2](https://github.com/gritzapp/gritz/commit/d710ef24d4b447cd2b8d91d57704ea924f3f1dc6))
* share one capped Postgres pool per test binary ([d7288fc](https://github.com/gritzapp/gritz/commit/d7288fc619b6703441cd23d078500caf50261782))
* share the runner event polling helper in teststore ([8bc80cb](https://github.com/gritzapp/gritz/commit/8bc80cbe8906ea9ed39aa205e64ff339998a5d77))
* shorten the Postgres healthcheck interval to 1s instead ([0fc38a7](https://github.com/gritzapp/gritz/commit/0fc38a78ba24e6f08c9334153f8b8cfeb9776459))
* **skills:** add interactive refactoring loop to gritz-orchestrator ([d09994b](https://github.com/gritzapp/gritz/commit/d09994beb7a0161ea18996fad57b32d6d4e0556d))
* **skills:** make proposal visualizations opt-in ([541d360](https://github.com/gritzapp/gritz/commit/541d360f387359a548f48cba27f051b3ffa45b13))
* **skills:** move the proposal template to its own file ([3913475](https://github.com/gritzapp/gritz/commit/39134759ac06e480f665203e990d9f6bfed2cd68))
* **skills:** require a Go API outline in proposals ([d941588](https://github.com/gritzapp/gritz/commit/d941588a25c72e1d6f45673414a2bbe3dc84627e))
* **skills:** require a motion canvas visualization in proposals ([8b8359f](https://github.com/gritzapp/gritz/commit/8b8359f773bf54895d05385089cdc573a3646907))
* **sqlite:** assert migrated schemas against golden files ([1a3b7f3](https://github.com/gritzapp/gritz/commit/1a3b7f363ac235e6aa7dc47a738d25536182527c))
* **sqlite:** inline the database setup in the Migrate tests ([ed40719](https://github.com/gritzapp/gritz/commit/ed407190f414518da898bfa8ac651995e2a2bda0))
* **sqlite:** leave the pool size to the caller ([a448a8e](https://github.com/gritzapp/gritz/commit/a448a8e745f19cc3fbf621c561da0140de245f59))
* **sqlite:** move SQLite open and migrations into internal/x/sqlite ([c391c90](https://github.com/gritzapp/gritz/commit/c391c90dcee9c83892a28b8fe7f1d540c7471565))
* start Postgres in the background in the test job ([e74e019](https://github.com/gritzapp/gritz/commit/e74e019c6f44bb71585d412c124e85f60e137457))
* **store:** inline the event literals in TestCreateEvent_XID ([103d07f](https://github.com/gritzapp/gritz/commit/103d07fd744eb4fa5eaca0a93e46d7dcb3fbde79))
* **store:** paginate ListRunnerEvents with internal/x/pagination ([18a8e63](https://github.com/gritzapp/gritz/commit/18a8e63358a4e39b67c973686044f0a8096f234b))
* **store:** remove TestCreateEvent_XID ([6e3e3a9](https://github.com/gritzapp/gritz/commit/6e3e3a9bed96a1d57529dc8f4248905068a6a6ac))
* **store:** rename txXID to xid in TestCreateEvent_XID ([87b3bb1](https://github.com/gritzapp/gritz/commit/87b3bb183afeddad75ef459b50c6c13e99c66ab1))
* **store:** stop TestClaimDueSchedules_Concurrent claiming other rows ([c9274e7](https://github.com/gritzapp/gritz/commit/c9274e778b1026db5716dc08ecc6b1705a99dc7c))
* **store:** validate ListRunnerEvents page size and cursor in the store ([9a95b2a](https://github.com/gritzapp/gritz/commit/9a95b2a8b24314648dd4afd79a25d17b0a80825d))
* **taskevents:** use wakeup signals for Read and Wake ([f2424e6](https://github.com/gritzapp/gritz/commit/f2424e6c19f5b169bdcff12adba27b83466a36fe))
* **testrunner:** move the fake event log server into testrunner ([9acba57](https://github.com/gritzapp/gritz/commit/9acba571b777d0f36a392d99f7e270e7ed8e253e))
* **teststore:** take WaitRunnerEvents parameters as a struct ([8954258](https://github.com/gritzapp/gritz/commit/8954258ffb6e0c24b6adc070088fd7b43936b32d))
* **validatescript:** drop process supervision ([7407b74](https://github.com/gritzapp/gritz/commit/7407b74c1ffd9e1f45dade32a68fc8aa46bc65d6))
* **validatescript:** move under internal/x/awsmicrovm ([adaaac2](https://github.com/gritzapp/gritz/commit/adaaac2a96bc71fc5084a12e53c78f00aef9ab4d))
* **validatescript:** run tests in parallel ([d8648dd](https://github.com/gritzapp/gritz/commit/d8648dd3b48048f79682411de7ac248f066fb458))
* **workspace:** remove unused LambdaMicroVM.Environ ([1df9160](https://github.com/gritzapp/gritz/commit/1df9160240ebf6c1747e2893970fed0696352ca2))
* write command events at the call sites ([0ce3a3b](https://github.com/gritzapp/gritz/commit/0ce3a3b0fa515d88560fa87eb990f551e9617837))

## [3.14.0](https://github.com/gritzapp/gritz/compare/v3.13.0...v3.14.0) (2026-10-12)


### Features

* **runner:** add the Backend and Sandbox interfaces to the backends ([0a62e6c](https://github.com/gritzapp/gritz/commit/0a62e6cbe5da0201ce7e5f50f3895db802098dea))
* **runner:** serve the Docker driver on a unix socket ([2341175](https://github.com/gritzapp/gritz/commit/23411756fc396890c302c44077dd720b3ea38d37))


### Bug Fixes

* **agent:** log the api_retry error under the err key ([343f38f](https://github.com/gritzapp/gritz/commit/343f38fbe84819f1c325d8851840bd4890691db8))
* **agent:** read agent stream lines of any length and log Claude results ([c59a7b9](https://github.com/gritzapp/gritz/commit/c59a7b9033bb83bf9b0b3b800c39c23fec28a284))
* **driver:** log the lambda hooks error under the err key ([9ef9fc4](https://github.com/gritzapp/gritz/commit/9ef9fc4c03bd55b43188eb21f0903abfcb599353))


### Miscellaneous

* **agent:** read agent output with a generic lines.Read iterator ([28016a5](https://github.com/gritzapp/gritz/commit/28016a517cd729399ffb2329d8942bf64a104e61))
* describe the driver server architecture in CLAUDE.md ([c664ba3](https://github.com/gritzapp/gritz/commit/c664ba37e42bbb94d0ec72b87a4d0c48ac5d35a3))
* **driver:** remove the one-shot driver ([7f2961b](https://github.com/gritzapp/gritz/commit/7f2961bf6e0d8ebfab9eb2cc499914bd12a32749))
* **driver:** serve the Lambda hooks from the driver command ([ef8c264](https://github.com/gritzapp/gritz/commit/ef8c264db218170f6d2c31e121a54cea5dcdfb02))
* **driver:** strip leftovers from driverserver and agent.Driver ([7417aff](https://github.com/gritzapp/gritz/commit/7417aff88c41c6a76c4d7528a1dacb902a2e8b83))
* **proposal:** plan the driver-server switch-over ([e7dc01d](https://github.com/gritzapp/gritz/commit/e7dc01d562c5765f336c8c0e3bc80c87bfdf5483))
* **proposal:** split Backend and Sandbox in the driver-server design ([854fff3](https://github.com/gritzapp/gritz/commit/854fff3374008bf3eb07a8780fab142929c3519d))
* remove outdated driver-server diagrams ([c3409f4](https://github.com/gritzapp/gritz/commit/c3409f479056bb12218c51f6ab6a5979b7175633))
* **runner:** delete the v1 backend interface ([84fd060](https://github.com/gritzapp/gritz/commit/84fd060c795c937034ef6598d13b1ebcd030f06a))
* **runner:** drop the experimental --backend aliases ([56f8880](https://github.com/gritzapp/gritz/commit/56f8880cd00d2a665fdeda90a7638ec1ec3667db))
* **runner:** hold a run's state on a taskRun ([ec4000d](https://github.com/gritzapp/gritz/commit/ec4000de0cdd106014df6c50036d5f95f8d19df0))
* **runner:** keep the task registry in sync with taskstate ([e24d417](https://github.com/gritzapp/gritz/commit/e24d4170a80a27bc3ddbbe1ddb1349c2e7232e6f))
* **runner:** kill tasks through the driver's Stop ([2c5c8db](https://github.com/gritzapp/gritz/commit/2c5c8db6c52259267f0317043d4657a3ac6f2c52))
* **runner:** load, prune and check running through BackendV2 ([5a3c6c0](https://github.com/gritzapp/gritz/commit/5a3c6c0b3137e081cd96e9feaf67641844345f38))
* **runner:** move taskRun into run.go ([e58e9a2](https://github.com/gritzapp/gritz/commit/e58e9a2c54db6f3782e9a494b61ef881fd62ad07))
* **runner:** promote the experimental backends ([8e9db25](https://github.com/gritzapp/gritz/commit/8e9db2501126347906511302dd152456e810f95f))
* **runner:** remove sandboxes through BackendV2 ([4c3c852](https://github.com/gritzapp/gritz/commit/4c3c8520df114cc193d46de8bd33811b0f839404))
* **runner:** remove the old docker and lambda-microvm backends ([1233735](https://github.com/gritzapp/gritz/commit/1233735b0424441f1bfb2da50882c45e51729760))
* **runner:** rename BackendV2 and SandboxV2 to Backend and Sandbox ([58270f2](https://github.com/gritzapp/gritz/commit/58270f213745c284c27d18c8904451b6b142fc80))
* **runner:** rename files and variables for TaskManager and TaskRunner ([d2d6e22](https://github.com/gritzapp/gritz/commit/d2d6e2223258102cdd21ea8f8289d4d133110a3a))
* **runner:** split Runner into TaskManager and TaskRunner ([c033a1a](https://github.com/gritzapp/gritz/commit/c033a1abcca386b2148a1272fb82a39d5551d4ad))
* **runner:** start tasks through BackendV2 ([1786334](https://github.com/gritzapp/gritz/commit/1786334c22b27e6c9c753d8e54a0b2af910df1a4))
* **runner:** supervise runs over the driver protocol ([f97224c](https://github.com/gritzapp/gritz/commit/f97224cb4d9f36e75a91a505d4e83f58fa243965))
* **runner:** treat a foreign handle as an invalid handle ([72898c2](https://github.com/gritzapp/gritz/commit/72898c24f04be4c3d173bc5ea93f8c74834b6f3b))
* **runner:** use cenkalti/backoff for retries ([3ed318e](https://github.com/gritzapp/gritz/commit/3ed318e9e3d0bf8b25df1285b8a9b38c5b2d807d))
* **skills:** add comment-command skill ([75b347a](https://github.com/gritzapp/gritz/commit/75b347ae4b83a56a95fdeacd660a7aa585475a48))
* **skills:** filter Done cards when reading the board ([15f07b1](https://github.com/gritzapp/gritz/commit/15f07b1373d82484c56afb7ca4bd1023cf572e05))

## [3.13.0](https://github.com/gritzapp/gritz/compare/v3.12.0...v3.13.0) (2026-10-11)


### Features

* **driver:** deliver agent files in driver.v1 RunSpec ([50527af](https://github.com/gritzapp/gritz/commit/50527af6ecceffdacddb946aa4c20a7c31a508d8)), closes [#1701](https://github.com/gritzapp/gritz/issues/1701)
* **runner:** add experimental Lambda MicroVM backend on the driver server ([c30ca80](https://github.com/gritzapp/gritz/commit/c30ca80324e8203c4dd895716bb75a75e56de6df))


### Bug Fixes

* **runner:** remove stray line from experimental lambda microvm Dockerfile ([b15c660](https://github.com/gritzapp/gritz/commit/b15c660a15c4384f2734530d39f349dcefcb4bb3))


### Miscellaneous

* **driver:** inline provisioning test files ([bc6eebc](https://github.com/gritzapp/gritz/commit/bc6eebc5d7e29194a39eb6476374740464f84554))
* **driver:** keep the provisioned marker under FileRoot ([4ae638f](https://github.com/gritzapp/gritz/commit/4ae638fb7a2818cc40301a65aa51f17451ff2a0f))
* **runner:** keep the experimental lambda backend self-contained ([ba8a402](https://github.com/gritzapp/gritz/commit/ba8a40232903041b152d52ad87d8fbc2ed3eece3))
* **runner:** serve lambda hooks from the driver server ([6201504](https://github.com/gritzapp/gritz/commit/6201504ff59d8249cf62bdd2bd77b906d85e70ef))
* **runner:** use the official Lambda MicroVMs Go SDK ([0c56760](https://github.com/gritzapp/gritz/commit/0c56760571e20c09265dd51b530031bb4fec393e))

## [3.12.0](https://github.com/gritzapp/gritz/compare/v3.11.0...v3.12.0) (2026-10-11)


### Features

* **runner:** tunnel experimental docker driver connections through docker exec ([b2bc19b](https://github.com/gritzapp/gritz/commit/b2bc19b06117fb92f5ddfbccee78094e6d5124be)), closes [#1697](https://github.com/gritzapp/gritz/issues/1697)


### Bug Fixes

* **runner:** bound experimental docker Wait retries ([3e9f436](https://github.com/gritzapp/gritz/commit/3e9f436f0415b3e80543a382eb5b205eee21c092)), closes [#1687](https://github.com/gritzapp/gritz/issues/1687)
* **runner:** clean up after a failed experimental docker Launch ([1ccdc9b](https://github.com/gritzapp/gritz/commit/1ccdc9ba1199fc6b2d1f0e22dd76a38413c2db89)), closes [#1685](https://github.com/gritzapp/gritz/issues/1685)
* **runner:** reject network_mode host in the experimental docker backend ([90cc114](https://github.com/gritzapp/gritz/commit/90cc114853ace123a38aac1f9dd5a9e09662863f)), closes [#1688](https://github.com/gritzapp/gritz/issues/1688)
* **runner:** report a running experimental docker container as running ([a32e320](https://github.com/gritzapp/gritz/commit/a32e3208d4c8b8408dd6f4eaa0a2b62b9419b663)), closes [#1684](https://github.com/gritzapp/gritz/issues/1684)


### Miscellaneous

* add motion canvas diagrams of two experimentaldocker bugs ([5e6e276](https://github.com/gritzapp/gritz/commit/5e6e276d2834b33d36cf8b3cfa2cf8945263f860))
* only verify motion canvas diagrams with playwright when asked ([a630f3d](https://github.com/gritzapp/gritz/commit/a630f3d164b7feb1afa4136d064c741afe1608ad))
* **runner:** drop driverclient's driverserver import ([b983a2e](https://github.com/gritzapp/gritz/commit/b983a2eca2b828afba2de570676aa36c306f9a1d))
* **runner:** move tool proxy logic into internal/x/stdioproxy ([d89cdba](https://github.com/gritzapp/gritz/commit/d89cdba1eb83313bc6d39e77632b11c66f9a9bba))

## [3.11.0](https://github.com/gritzapp/gritz/compare/v3.10.0...v3.11.0) (2026-10-11)


### Features

* **runner:** add ExperimentalDocker backend ([d321a71](https://github.com/gritzapp/gritz/commit/d321a712528d2345768c51ef04e1768c1f56dfcf))
* **runner:** add flag to opt into the experimental docker backend ([83d309e](https://github.com/gritzapp/gritz/commit/83d309e58650180b49d4f3a1a3551f7caaa5c256))


### Miscellaneous

* **runner:** drop the experimental Docker e2e tests for now ([31d9367](https://github.com/gritzapp/gritz/commit/31d9367151290a932279fd2436c2b9c74d3904be))
* **runner:** move the experimental Docker backend into its own package ([e743718](https://github.com/gritzapp/gritz/commit/e7437185e212939206ec54c7ce1c40201ea3538d))
* **runner:** reject foreign handles inside the experimentaldocker backend ([0c746d0](https://github.com/gritzapp/gritz/commit/0c746d0dd0342f4b3e3aa7dcce613b70b14672c5))

## [3.10.0](https://github.com/gritzapp/gritz/compare/v3.9.4...v3.10.0) (2026-10-08)


### Features

* **driver:** add gritz driver --serve ([ae72f48](https://github.com/gritzapp/gritz/commit/ae72f48daa12ed61aafb35152d1e0ba763e8a2d1))
* **proto:** add driver.v1 service, first cut ([e70ba70](https://github.com/gritzapp/gritz/commit/e70ba700be7a45293384ce922c6cfa9a03efa209))
* **runrecord:** add the driver's run record ([4751326](https://github.com/gritzapp/gritz/commit/47513266a19a56d72515bea8e4e30e2bf5bf4897))


### Bug Fixes

* **webui:** always start the task sidebar collapsed on small screens ([c6aeb22](https://github.com/gritzapp/gritz/commit/c6aeb22ecee473ea061c3aedae6b87704b4ef12a))
* **webui:** show nav items as icons on mobile ([cfd31b2](https://github.com/gritzapp/gritz/commit/cfd31b21be8dc6c03e379ad15b645364d022e8a1))


### Miscellaneous

* add driver server proposal diagram and split diagrams into projects ([5c0fd44](https://github.com/gritzapp/gritz/commit/5c0fd44486ece4c9da3c079db99bbc225202234f))
* add motion canvas diagram of the lambda microvm start flow ([1108adf](https://github.com/gritzapp/gritz/commit/1108adffc5dae56e13a80484f3d539f969ec162c))
* add motion canvas diagram of the task creation flow ([86c7c59](https://github.com/gritzapp/gritz/commit/86c7c59f7d9281efafb1c3bd3ae73d91fca9b665))
* add motioncanvas mise task and skill ([3c44195](https://github.com/gritzapp/gritz/commit/3c44195fea26e9992cef89c2e62d59d462091f3c))
* **agent:** build dummy MCP server envs with envx.FromMap ([03547b7](https://github.com/gritzapp/gritz/commit/03547b770b8730c24bdbe76283db5dd53cba9781))
* **agent:** build run envs inline with slices.Concat ([17f7bba](https://github.com/gritzapp/gritz/commit/17f7bbaaff5f815f217435c8736ce901faf88369))
* **agent:** describe Driver.Env without naming its callers ([2f8f148](https://github.com/gritzapp/gritz/commit/2f8f14811a46164f1a1020945ae79547865b91e8))
* **agent:** drop the agent env tests in favor of envx.TestExpand ([4c0b28b](https://github.com/gritzapp/gritz/commit/4c0b28b36a56427dcfa45450977c775f65ec42dd))
* **agent:** drop the dummy MCP env comment ([b988507](https://github.com/gritzapp/gritz/commit/b98850753b9d59983ce269101581e7a989c87907))
* **agent:** drop the Options.Env comment ([cd68b4e](https://github.com/gritzapp/gritz/commit/cd68b4ed4842ff0f74567bd401dd498e3bc9adb7))
* **agent:** layer the run environment over the driver's ([a776c7a](https://github.com/gritzapp/gritz/commit/a776c7a587aac181f5f586584aec05faefd2d41a))
* **agent:** make the run env the complete child environment ([884ed9e](https://github.com/gritzapp/gritz/commit/884ed9e1bb65e3a171a690a2f7832a63b123dc01))
* **agent:** move env expansion into x/envx as Expand ([e3e4080](https://github.com/gritzapp/gritz/commit/e3e408060bf08941848ce0619ceb9fc807bd9f55))
* **agent:** thread a per-run environment through the driver ([5b789dd](https://github.com/gritzapp/gritz/commit/5b789ddd294d5f8cd07a33ad71010c2d1813ac7f))
* authenticate the runner to the driver with an optional public key ([3f40df8](https://github.com/gritzapp/gritz/commit/3f40df874cb001c0be51f64348e118894aa257af))
* **driver:** move serve and signal handling out of the command ([10106bb](https://github.com/gritzapp/gritz/commit/10106bb75b9a5f3c5db48d6ea7f2ff9a44d95105))
* phase the driver server rollout behind an experimental Docker backend ([d137351](https://github.com/gritzapp/gritz/commit/d1373513cfa107b64d2e040751b686f4993d41e3))
* point the orchestrator skill at the gritzapp org board ([5486a8e](https://github.com/gritzapp/gritz/commit/5486a8e0846ccff8db8d424a2ceaa3cb9f5222de))
* replace the driver outbox with a response log read from a runner offset ([ef878d5](https://github.com/gritzapp/gritz/commit/ef878d5e2273ad66881cd1d9769f0a95d9bc0f7c))
* route driver reports through the runner in the driver server proposal ([ebc2a05](https://github.com/gritzapp/gritz/commit/ebc2a05ebc3a76e9b0517b21647bbdae1ef223e5))

## [3.9.4](https://github.com/gritzapp/gritz/compare/v3.9.3...v3.9.4) (2026-10-04)


### Miscellaneous

* drop gritz- prefix from published image names ([ff815d4](https://github.com/gritzapp/gritz/commit/ff815d4aa4d6846bc7a7099b51fc5e0afc8898fb))
* hardcode published image names ([99ef2d6](https://github.com/gritzapp/gritz/commit/99ef2d60335cec96fd4a6044201b1afa063f52eb))
* move examples and workspace images to gritzapp/workspaces ([47f2e25](https://github.com/gritzapp/gritz/commit/47f2e25c64314681f22dc5e0fe20d69f88a82a68))
* move github app manifest to gritzapp/infra ([b2e3802](https://github.com/gritzapp/gritz/commit/b2e3802cd7e8d8d1cb16f166391688a6e7d669a2))

## [3.9.3](https://github.com/gritzapp/gritz/compare/v3.9.2...v3.9.3) (2026-10-04)


### Bug Fixes

* **webui:** align timeline rail markers with card icons ([f822644](https://github.com/gritzapp/gritz/commit/f822644894dd23c3c6cd34863bc4190f3d61e6ca)), closes [#1649](https://github.com/gritzapp/gritz/issues/1649)


### Miscellaneous

* move deployment config and secrets to gritzapp/infra ([fceaa44](https://github.com/gritzapp/gritz/commit/fceaa44bad82078a54b9fbac68704103e4c150fd))
* move repo references to gritzapp/gritz ([f1b702a](https://github.com/gritzapp/gritz/commit/f1b702a8f4d67d3c17f4f998aef79d87a84a0990))
* **secrets:** drop stale fly-era values from sops.env.yml ([ae5ba27](https://github.com/gritzapp/gritz/commit/ae5ba2763328fcbf84bdd68e80cc8245fa8d4d3c))
* **webui:** regenerate route tree ([a9aa5a5](https://github.com/gritzapp/gritz/commit/a9aa5a53defbceb6058c98a2d6520f88969d6680)), closes [#1655](https://github.com/gritzapp/gritz/issues/1655)

## [3.9.2](https://github.com/icholy/gritz/compare/v3.9.1...v3.9.2) (2026-10-04)


### Miscellaneous

* disable build cache for debian workspace image ([2e8dcd5](https://github.com/icholy/gritz/commit/2e8dcd590199482cbb6c0d9833c0a50d0a7c0def))
* **webui:** ignore tanstack router temp dir ([66bd141](https://github.com/icholy/gritz/commit/66bd1412af42c85a8da33cb7e76bd892b8a075e3))
* **webui:** regenerate route tree ([d487f5d](https://github.com/icholy/gritz/commit/d487f5d7a8abe686c12a56d446858ffca824e94f))

## [3.9.1](https://github.com/icholy/gritz/compare/v3.9.0...v3.9.1) (2026-10-04)


### Miscellaneous

* **deps:** update dependency pnpm to v11.28.0 ([f7b4ffb](https://github.com/icholy/gritz/commit/f7b4ffb066cce5819cfd3987941bfc633f92947f))
* disable build cache for mise workspace image ([745154d](https://github.com/icholy/gritz/commit/745154d2889e17ff913a1b0e198b940b962e2491))

## [3.9.0](https://github.com/icholy/gritz/compare/v3.8.0...v3.9.0) (2026-10-03)


### Features

* **webui:** drop status transition from sandbox exited timeline entry ([17c8754](https://github.com/icholy/gritz/commit/17c8754cdca19fd6f3c3e4ae7b4c691274c129e3))
* **webui:** move timeline card icons into card headers ([f9877fb](https://github.com/icholy/gritz/commit/f9877fb45d3deb4a81ab60adb15b0a1852b9086e))


### Bug Fixes

* **driver:** interrupt setup commands on cancellation ([3eda9e4](https://github.com/icholy/gritz/commit/3eda9e449709f7518daf79dad7d55cf92ca6b18c))
* **shell:** spawn non-login shell so image PATH is preserved ([089c6ac](https://github.com/icholy/gritz/commit/089c6ac2b8af4acfe3534367cd2d3020bf568b64))


### Miscellaneous

* **deps:** update dependency @bufbuild/buf to v1.73.0 ([4700d4b](https://github.com/icholy/gritz/commit/4700d4be1fa809f1cfebb2427c554f6371592961))
* **deps:** update dependency @bufbuild/protobuf to v2.15.0 ([24e5211](https://github.com/icholy/gritz/commit/24e521120aa58d6230c1a8932a60a9b25057c149))
* **deps:** update dependency @bufbuild/protoc-gen-es to v2.15.0 ([a967442](https://github.com/icholy/gritz/commit/a96744290263d254d91d117a1c5b4318d6b6b00c))
* **deps:** update dependency @types/node to v24.19.0 ([a1c3f62](https://github.com/icholy/gritz/commit/a1c3f621d5ae3b17cf6d4f35362e32c67c2c58c8))
* **deps:** update dependency prettier to v3.9.8 ([4fc47a1](https://github.com/icholy/gritz/commit/4fc47a178f03dbfdbc7b9b2a1423f567715817ad))
* **deps:** update dependency sops to v3.13.3 ([3af82bd](https://github.com/icholy/gritz/commit/3af82bd936ad9481147ae058abed40602fc8474a))
* **deps:** update tailwindcss monorepo to v4.3.3 ([863af03](https://github.com/icholy/gritz/commit/863af03fa76d43fe7e1df06f9831fa782b09dbec))
* **deps:** update tanstack-router monorepo ([42b1622](https://github.com/icholy/gritz/commit/42b1622fec849da27678c19473077e16ff96b0cf))
* reorganize internal packages under runner, server, and x ([ea7ad7a](https://github.com/icholy/gritz/commit/ea7ad7a981ba69e225363a2f4437336f3c345e77))

## [3.8.0](https://github.com/icholy/gritz/compare/v3.7.0...v3.8.0) (2026-09-29)


### Features

* **auth:** refresh expired cookie sessions with the refresh token ([c75e726](https://github.com/icholy/gritz/commit/c75e7265082669217a55ad6efc94ca8d4cbd4490))


### Miscellaneous

* **deps:** update dependency age to v1.3.2 ([f8001d6](https://github.com/icholy/gritz/commit/f8001d6ff05b6b1dbf918cda09b9360dc70becad))
* **deps:** update dependency eslint-plugin-react-refresh to v0.5.7 ([e5df6a2](https://github.com/icholy/gritz/commit/e5df6a26a170855f92fe1498028624760d9a8bbb))

## [3.7.0](https://github.com/icholy/gritz/compare/v3.6.0...v3.7.0) (2026-09-29)


### Features

* add a draft task status ([1e6b81e](https://github.com/icholy/gritz/commit/1e6b81e31bd4f0a6f0f660bbb3651935b0d05d2f))
* **webui:** create a draft task from the new task page ([18851a8](https://github.com/icholy/gritz/commit/18851a8a09673c03a35c3e523fc0393f288c00bd))


### Miscellaneous

* **deps:** update dependency pnpm to v11.27.1 ([540d166](https://github.com/icholy/gritz/commit/540d16607089921f278afb86b19bded8b4be79b6))
* **deps:** update radix-ui-primitives monorepo ([5b36f2e](https://github.com/icholy/gritz/commit/5b36f2e48209cb9d4c7aac752fe39de0c048a75c))

## [3.6.0](https://github.com/icholy/gritz/compare/v3.5.1...v3.6.0) (2026-09-29)


### Features

* **server:** add a draft flag to CreateTask ([c08eb63](https://github.com/icholy/gritz/commit/c08eb637c532f8da80a9384709694d0c50b2a4b8))


### Bug Fixes

* **deps:** update module github.com/zitadel/zitadel-go/v3 to v3.30.0 ([0aa90cf](https://github.com/icholy/gritz/commit/0aa90cfb104ce8a71da90110f396748d339adc8e))


### Miscellaneous

* **deps:** update dependency @types/node to v24.13.6 ([44e68b4](https://github.com/icholy/gritz/commit/44e68b485086800cb096c710dbea9239ee826f54))
* **deps:** update dependency vitest to v4.1.11 [security] ([7635b11](https://github.com/icholy/gritz/commit/7635b116328d5b8509d7bfdd7f2b3025bf7ddbd4))

## [3.5.1](https://github.com/icholy/gritz/compare/v3.5.0...v3.5.1) (2026-09-25)


### Bug Fixes

* **webui:** invalidate the edited schedule on save ([227d5c0](https://github.com/icholy/gritz/commit/227d5c0a50eda59f7261c9a40f76ae4ae1cfb7b3))
* **webui:** refresh schedules after an edit ([5af9d8b](https://github.com/icholy/gritz/commit/5af9d8bc1a429066a6d9c1a929d51ab3bfafe58f))
* **webui:** render the default namespace in the normal text color ([c04a00a](https://github.com/icholy/gritz/commit/c04a00aa2721762584cc0e99f9af8b1465a8067d)), closes [#1612](https://github.com/icholy/gritz/issues/1612)


### Miscellaneous

* **webui:** drop the schedule SSE invalidation test ([b2b550e](https://github.com/icholy/gritz/commit/b2b550eb6c25329abc044aa47973575f6775d696))

## [3.5.0](https://github.com/icholy/gritz/compare/v3.4.0...v3.5.0) (2026-09-22)


### Features

* **dev:** add example secret to dummy workspace ([80ab461](https://github.com/icholy/gritz/commit/80ab461bea658618dc38e6159aa509474e5eb4d3))
* **webui:** show the task namespace alongside runner and workspace ([092bf9f](https://github.com/icholy/gritz/commit/092bf9f1f887a747c2bccc86f3b6630748755c0b))


### Miscellaneous

* **logship:** hold the in-flight request instead of a chunk struct ([119081d](https://github.com/icholy/gritz/commit/119081d016a13d0fff106438ec5a2a92e13bbcff))

## [3.4.0](https://github.com/icholy/gritz/compare/v3.3.0...v3.4.0) (2026-09-19)


### Features

* **webui:** replace the icon with the new gritz logo ([66a3a2f](https://github.com/icholy/gritz/commit/66a3a2fdeeb21273b602edb92f3b466c66599d0b))

## [3.3.0](https://github.com/icholy/gritz/compare/v3.2.0...v3.3.0) (2026-09-19)


### Features

* **bytetrie:** add a byte-keyed trie with longest-prefix lookup ([459e508](https://github.com/icholy/gritz/commit/459e508cca989506e2791d56a92adad6429b4aa0))
* **driver:** mask declared secrets in the shipped log ([542c08e](https://github.com/icholy/gritz/commit/542c08e6bd4e9c9417af968ffd27f2d6650d1fe7))
* **redact:** mask known secret values in a byte stream ([d942136](https://github.com/icholy/gritz/commit/d9421362c440cb4a10964c6b6f6ed71eaf3961e0))
* **redactv2:** add a trie-backed masking Writer ([91b846f](https://github.com/icholy/gritz/commit/91b846f70bb59f28f9c36956b41d6393e40ff79e))
* **webui:** render the logs tab on a dark surface ([5d93a3d](https://github.com/icholy/gritz/commit/5d93a3de230c48aa29357a9ea14033b6615b15b0))
* **workspace:** declare secrets in the workspace config ([abd7c3e](https://github.com/icholy/gritz/commit/abd7c3e3fab3af5241f7a6766fde884c54e5674e))


### Bug Fixes

* **command/logs:** only follow when the -f flag is set ([50e9c0a](https://github.com/icholy/gritz/commit/50e9c0a9ea2dddd2075d234356c7a9229be5daa0))
* **logship:** let only the tick cut a partial chunk ([f861860](https://github.com/icholy/gritz/commit/f861860b871c5e46c87ff1678019ea2c29e3cf7d))
* **redact:** order mask rules by descending value length ([3e160c5](https://github.com/icholy/gritz/commit/3e160c53d6dc12f604da517ba44af9eab9625075))


### Miscellaneous

* **bytetrie:** move package under internal/x ([dae335f](https://github.com/icholy/gritz/commit/dae335fb93f0a69f3eaa1e8af69e423833d86073))
* **command/logs:** inline the log loops ([d88bd7c](https://github.com/icholy/gritz/commit/d88bd7cd7026caa20bb008eea3fb752d665c0b70))
* **gritzclient:** add ShippedLog to the client mock ([09fc807](https://github.com/icholy/gritz/commit/09fc807f02381184fd6d6191bcfd7b12109d5b74))
* **logship:** construct the shipper from an Options struct ([b27157f](https://github.com/icholy/gritz/commit/b27157fcf6a7ff79559591cb441ef4b3feecdada)), closes [#1593](https://github.com/icholy/gritz/issues/1593)
* **logship:** mask secrets in the shipper, not at the tee ([8c1ed33](https://github.com/icholy/gritz/commit/8c1ed3385b767861abff86a81a5addf52204c60e))
* **logship:** mask through a redactv2.Writer ([59adb17](https://github.com/icholy/gritz/commit/59adb176a0eda693f8a2af73d0e091cf266d3328))
* **logship:** move chunk cutting into the drain ([d2287e5](https://github.com/icholy/gritz/commit/d2287e57bdb72e9f17398c586f1fbc066875ddae)), closes [#1592](https://github.com/icholy/gritz/issues/1592)
* **logship:** use x/sync semaphore for sendSem ([9da3f3e](https://github.com/icholy/gritz/commit/9da3f3ea58b0882cfcc60ae85053765e9fd921b0))
* mark secret-hygiene-for-shipped-driver-logs as implemented ([cb44d5a](https://github.com/icholy/gritz/commit/cb44d5a7d285c41eb10129a5391fece19e161ddb))
* **redact:** drop prefix rules, add a String entry point ([3b10bb7](https://github.com/icholy/gritz/commit/3b10bb7b217958f7c6c59e7dd1c964b8b2dedd23))
* **redact:** implement String with the Transformer ([0775039](https://github.com/icholy/gritz/commit/0775039c7d33bd5d77010698dbe2d8f11934527f))
* **redact:** retire the transformer chain, rename redactv2 ([bc6e972](https://github.com/icholy/gritz/commit/bc6e9721457bdebd7503902acadd16134d9ea58d))
* **secrets:** document the workspace secrets: map ([ae089b3](https://github.com/icholy/gritz/commit/ae089b309e6474a3d3465eef00bb1a6c87667e69))
* **secrets:** drop the example-config load test ([0ab76a8](https://github.com/icholy/gritz/commit/0ab76a83ffacbbc2a1dd57e0b1f1dd11e7989579))
* **secrets:** drop the explanatory comments from the examples ([1db5622](https://github.com/icholy/gritz/commit/1db56225149061e8efff48b2d0d11cd2c7d78dc9))
* **workspace:** drop secret validation and its tests ([c105463](https://github.com/icholy/gritz/commit/c105463217b0108ae1daddfe74208a92e7a1e806))
* **workspace:** trim secret validation to reserved names ([c49c2eb](https://github.com/icholy/gritz/commit/c49c2ebac487f0dbaf0b16b9d97825b1526dbec6))

## [3.2.0](https://github.com/icholy/gritz/compare/v3.1.0...v3.2.0) (2026-09-06)


### Features

* **agent:** add the driver log shipper ([4a22c70](https://github.com/icholy/gritz/commit/4a22c70d7276fbd404b23cb84161464cb36ae47b))
* **cli:** read gritz logs from the server ([0325f83](https://github.com/icholy/gritz/commit/0325f83385af55b637595671138710805821888c))
* **driver:** wire the log shipper into the driver ([4b9bdb6](https://github.com/icholy/gritz/commit/4b9bdb67a4a328cc32284d6fc1e6621381dba960))
* **server:** add log chunk append and list RPCs ([4de7da0](https://github.com/icholy/gritz/commit/4de7da0a0f0cdde1541e70cdf7cdf77076138fc9))
* **store:** add log chunk queries and store methods ([a8fc72b](https://github.com/icholy/gritz/commit/a8fc72bd8eb39a449726eb45443c0cca6d9a41bc))
* **store:** add log_chunks table migration ([f7833c9](https://github.com/icholy/gritz/commit/f7833c98f8de10cded69b65073ac708bdee0781b))
* **webui:** add a logs tab to the task page ([7abae8d](https://github.com/icholy/gritz/commit/7abae8d902e00720a8eb6ce08cfa81abed1ea948))


### Bug Fixes

* **webui:** keep tailing the logs tab after a task goes terminal ([6af920d](https://github.com/icholy/gritz/commit/6af920d17e344daa9cb28ff3633bc363e7704be1))


### Miscellaneous

* **agent:** move the log shipper into internal/logship ([00ef9b8](https://github.com/icholy/gritz/commit/00ef9b8d4f7e726f49a4a9af6ad60012b2d81670))
* correct the log chunk list response in the proposal ([18c854f](https://github.com/icholy/gritz/commit/18c854fc8fa74183da1d9755e0ddaafd683263c3))
* **gritzclient:** add a log chunk iterator ([b81d348](https://github.com/icholy/gritz/commit/b81d348c21772c849ea7127d325115b9ee8cf408))
* mark ship-driver-logs-to-server as implemented ([0e1e67d](https://github.com/icholy/gritz/commit/0e1e67deb682456bb110ffaa30a1c521a0d9a941))

## [3.1.0](https://github.com/icholy/gritz/compare/v3.0.1...v3.1.0) (2026-09-05)


### Features

* **cli:** support --version on the root command ([78f4678](https://github.com/icholy/gritz/commit/78f46783f0f4106e83cb40de0ac623fd94f3d291))


### Bug Fixes

* **runner:** make the restart handler idempotent ([6f058ac](https://github.com/icholy/gritz/commit/6f058ac50d78082834c4c7b6a720e0ce275b9728)), closes [#1520](https://github.com/icholy/gritz/issues/1520)


### Miscellaneous

* add an ssh task for the dokku host ([c2eab54](https://github.com/icholy/gritz/commit/c2eab548978d32a022e8bc164ff5defe8a43d93a))
* **taskstate:** use shared atomicio.WriteFile ([2c0bd69](https://github.com/icholy/gritz/commit/2c0bd69d78eb7674c9c59683f390092003cdd0f7))
* update stale xagent references to gritz ([12310d9](https://github.com/icholy/gritz/commit/12310d92c41694af27d184442171e3d96762f63f))
* update the web ui screenshot ([0b9a0a8](https://github.com/icholy/gritz/commit/0b9a0a87e1596592d8993b1be885f4a151cf9c50))

## [3.0.1](https://github.com/icholy/gritz/compare/v3.0.0...v3.0.1) (2026-08-30)


### Bug Fixes

* **otel:** drop peer attributes from otelconnect RPC metrics ([973906b](https://github.com/icholy/gritz/commit/973906b2e92c0b0c7c6d2145e08e23a05842a54a)), closes [#1530](https://github.com/icholy/gritz/issues/1530)
* **server:** keep idle SSE streams alive behind proxies ([0c17b8f](https://github.com/icholy/gritz/commit/0c17b8f186b5290de7bda6c34377932887faa887))


### Miscellaneous

* correct the release description now that fly is gone ([3b71ac3](https://github.com/icholy/gritz/commit/3b71ac355c840cbc4eb85e285a15ba8c2b23a9b2))
* **deps:** update dependency pnpm to v11.16.0 ([48acb6c](https://github.com/icholy/gritz/commit/48acb6c90a86f08a1236e0800907de7d8e34dba2))
* **deps:** update radix-ui-primitives monorepo ([a6725ca](https://github.com/icholy/gritz/commit/a6725ca4feca6c7c8373810aaa02b3782b90d019))
* **gritzclient:** capture the keep-alive log through io.Pipe ([011bc03](https://github.com/icholy/gritz/commit/011bc03223513a5852f308ba10dbd9e350080c0d))
* **gritzclient:** drop the keep-alive test ([db4de97](https://github.com/icholy/gritz/commit/db4de97848c5273b444682e613acd680473379b5))
* **otel:** inline the otelconnect metric view ([20ae356](https://github.com/icholy/gritz/commit/20ae3564ee6b57158b580d5211a21c3c54737be0))
* remove fly.io and point the tooling at the dokku host ([da5340e](https://github.com/icholy/gritz/commit/da5340e8313070d2a8c89731d9666d91914d95c8))
* restore the deploy workflow, targeting the dokku host ([b93fb57](https://github.com/icholy/gritz/commit/b93fb5798362f659e25cb2cb9b43940c3aecd035))
* **server:** drop the keep-alive payload ([663793f](https://github.com/icholy/gritz/commit/663793ffad160fcc842ecea0c1f6f5508307b3b5))
* **server:** hard-code the SSE keep-alive interval ([aec4ccb](https://github.com/icholy/gritz/commit/aec4ccbc2fee3b1261e5304f86374929921ff0f8))
* **server:** rename the SSE keep-alive event to keepalive ([5d2b06c](https://github.com/icholy/gritz/commit/5d2b06c33c82890a057492cb24ab949533344728))
* **server:** send the SSE keep-alive as a real event ([53be81f](https://github.com/icholy/gritz/commit/53be81f8199b5da0f0f9ae4283c8bd0ea30e8fb5))
* **server:** use cmp.Or for the SSE keep-alive default ([4d7db27](https://github.com/icholy/gritz/commit/4d7db27e66326ce043d81c965a13c8863e0c8371))
* **sse:** restore the reader to its original form ([55103e1](https://github.com/icholy/gritz/commit/55103e1c2ca48644d0a3f1581be23dedd66d64a5))

## [3.0.0](https://github.com/icholy/gritz/compare/v2.18.0...v3.0.0) (2026-08-30)


### ⚠ BREAKING CHANGES

* The Go module path (github.com/icholy/gritz), protobuf package (gritz.v1), environment variable prefix (GRITZ_), config directory (~/.config/gritz), MCP server name, container name prefix (gritz-<task-id>), Docker image names, Fly app name, and public domain (gritz.dev) all change. Operational migration steps are required; see the PR description.

### Bug Fixes

* **deploy:** set HOME and make the bootstrap script resumable ([f006efc](https://github.com/icholy/gritz/commit/f006efcbacbf6d4fd8a3038901a5b59d789a8627))


### Miscellaneous

* **deploy:** add cloud-init for a dokku host on digitalocean ([ad5430b](https://github.com/icholy/gritz/commit/ad5430b7a766d6352b15a20d9e04fafce561f562))
* **deploy:** fill in the data migration from the live fly setup ([def8e95](https://github.com/icholy/gritz/commit/def8e953a111b13e6b1a5af96d69fc5e060f8b94))
* **deploy:** fix the deploy/import ordering and image requirement ([5665796](https://github.com/icholy/gritz/commit/5665796ba72ebf6503ffd5de5c83089f5bf2d526))
* **deps:** update dependency flyctl to v0.4.72 ([892d0b4](https://github.com/icholy/gritz/commit/892d0b46be3f5f1e393635da5f2a221187ae068c))
* **deps:** update dependency pnpm to v11.15.0 ([17a6096](https://github.com/icholy/gritz/commit/17a6096be27ee2d1e2db1987d3efc56e63462699))
* **deps:** update dependency pnpm to v11.15.1 ([916059a](https://github.com/icholy/gritz/commit/916059a7aead35b94369a7bca167eecd82c97877))
* **deps:** update radix-ui-primitives monorepo ([113c5f6](https://github.com/icholy/gritz/commit/113c5f67717e5ce7e563a14770a31edbf0129874))
* fix stale proposals/accepted links to proposals/implemented ([5421683](https://github.com/icholy/gritz/commit/542168381165ca53de4ceb46875e6f6ba3d4cf71))
* move implemented proposals from accepted to implemented ([d92beda](https://github.com/icholy/gritz/commit/d92bedaf74283c94f93ce89ca5189a7671e35477))
* remove the fly.io deployment workflow ([13fd05b](https://github.com/icholy/gritz/commit/13fd05b18dba0862f04d6feda1bd0f79d4a6f80e))
* rename project from xagent to gritz ([df210b4](https://github.com/icholy/gritz/commit/df210b4e39787b11ff5ec9bcadf2f29bc77bc15d))
* **secrets:** restore decryptability of sops.env.yml ([aa76b7d](https://github.com/icholy/gritz/commit/aa76b7da943b14f88b2741ec9f772c8cd8695148))
* **webui:** fix prettier formatting after rename ([3188be8](https://github.com/icholy/gritz/commit/3188be8392cdfc0226c404cceb6013997fc65202))

## [2.18.0](https://github.com/icholy/gritz/compare/v2.17.0...v2.18.0) (2026-07-25)


### Features

* **webui:** add task quick-switch menu ([079b66f](https://github.com/icholy/gritz/commit/079b66f90b44bd27d0093c3e93f77cfb536a6b48)), closes [#1510](https://github.com/icholy/gritz/issues/1510)


### Bug Fixes

* **deps:** update aws-sdk-go-v2 monorepo ([e29d5ea](https://github.com/icholy/gritz/commit/e29d5eab33166019fa019e4618ab9dbabd3113c2))
* **store:** stop schedule tests leaking rows into the due set ([e9cc543](https://github.com/icholy/gritz/commit/e9cc543bad7f66a2c7216398809fa1ce107799f5))


### Miscellaneous

* **deps:** update dependency @types/node to v24.13.3 ([c338133](https://github.com/icholy/gritz/commit/c338133f2684fccdb5e9f561d026319c17cc659a))
* **deps:** update dependency flyctl to v0.4.70 ([1c9e378](https://github.com/icholy/gritz/commit/1c9e3782d9fafb7218790ac69a86db577fcda596))
* **deps:** update dependency flyctl to v0.4.71 ([2729fc4](https://github.com/icholy/gritz/commit/2729fc436b4200aaa0e401d935124cd75ddc411b))
* **deps:** update dependency go to v1.26.5 ([478f7b2](https://github.com/icholy/gritz/commit/478f7b27d48843ac623ac22c7133bd01857302a8))
* **deps:** update dependency pnpm to v11.13.1 ([3109b96](https://github.com/icholy/gritz/commit/3109b96f62e59b59a8d379da6a1c198d3ac601fb))
* **deps:** update dependency vite to v8.1.5 ([033e36f](https://github.com/icholy/gritz/commit/033e36f9683824eb74c8f84ab51c8897225f7980))
* **deps:** update dependency vitest to v4.1.10 ([b7e39ef](https://github.com/icholy/gritz/commit/b7e39efba878b198dd083eb912ced142cc516e42))
* **deps:** update radix-ui-primitives monorepo ([d9a24ce](https://github.com/icholy/gritz/commit/d9a24ce705034300a9ccf916ea2fcc28bb233052))

## [2.17.0](https://github.com/icholy/gritz/compare/v2.16.0...v2.17.0) (2026-07-19)


### Features

* **schedule:** add RunSchedule RPC for manual one-off runs ([8a841ee](https://github.com/icholy/gritz/commit/8a841ee26accf0645e9ff9dda5511a8ac2670f72))
* **webui:** add Run now button to schedules list ([92b4dee](https://github.com/icholy/gritz/commit/92b4dee856e3a8d98e6562c976139d41811d3cce))


### Bug Fixes

* install tzdata in server image so non-UTC schedule timezones resolve ([327441a](https://github.com/icholy/gritz/commit/327441a8810a537f3b5c90b48356cc1d7583c7b0)), closes [#1480](https://github.com/icholy/gritz/issues/1480)


### Miscellaneous

* **schedule:** compare fired events with cmpx.OnlyFields ([b670e9f](https://github.com/icholy/gritz/commit/b670e9fb8a09b4ec27e508d35c3ac1dec05a9a54))
* **scheduler:** extract shared Fire from Scheduler.fire ([2c534fb](https://github.com/icholy/gritz/commit/2c534fbacca7f7de6c33b922220994d3fd3f8d55))
* **scheduler:** inline firedAt with new(now.UTC()) ([c2ca157](https://github.com/icholy/gritz/commit/c2ca15730c53d48108143b7bd17461f31b232192))
* **webui:** promote task sidebar actions to top-level ([fcede8b](https://github.com/icholy/gritz/commit/fcede8bc763aee3bbaed60195bcd5399642588fc))

## [2.16.0](https://github.com/icholy/gritz/compare/v2.15.0...v2.16.0) (2026-07-18)


### Features

* **webui:** add schedules list and create/edit views ([57cda24](https://github.com/icholy/gritz/commit/57cda2402b22aa72f9ef53bb10cf7e00a055660c))
* **webui:** remove cron preset buttons from the schedule form ([3df1828](https://github.com/icholy/gritz/commit/3df1828ada30b83684a3be206802edfe85248da3))
* **webui:** split the events page into full-width tabs ([3bc50f7](https://github.com/icholy/gritz/commit/3bc50f7c23941d1f7254b244a96e8ee0f3ab4e8e))


### Bug Fixes

* **server:** only flag instruction events as wakes when the task actually starts ([7a8f66c](https://github.com/icholy/gritz/commit/7a8f66c647f0c28d0aa3540692512a302e9f4acf))
* **webui:** make top nav span the full viewport width ([fcdf3ad](https://github.com/icholy/gritz/commit/fcdf3adc2338f2f99f55d4827e6be050578b61ae))
* **webui:** show archived badge next to status in task detail view ([07e2034](https://github.com/icholy/gritz/commit/07e2034eaa7f51d1039f8aa6a15460d2683fcd95))


### Miscellaneous

* **server:** inline instruction wake condition ([541ab80](https://github.com/icholy/gritz/commit/541ab80d69b0f49d24596235fcd1c71644bec2c6))
* **webui:** make tasks, workspaces, and members pages full width ([babb8d0](https://github.com/icholy/gritz/commit/babb8d015e902ff21f6b580e9b5a444527149217))

## [2.15.0](https://github.com/icholy/gritz/compare/v2.14.1...v2.15.0) (2026-07-17)


### Features

* **scheduler:** add scheduler worker that fires due schedules ([c176a18](https://github.com/icholy/gritz/commit/c176a181d561c9cdd71f75f6072b18e6054885b1))
* **server:** add schedule proto and RPC handlers ([073f573](https://github.com/icholy/gritz/commit/073f5738dc39458a607e70cc9d7156925e9ba3bd))
* **store:** add schedule model and store layer ([c1f1fdf](https://github.com/icholy/gritz/commit/c1f1fdf2417cdc648553e979a7c3bd4767981176))


### Bug Fixes

* **deps:** update aws-sdk-go-v2 monorepo ([1aff12b](https://github.com/icholy/gritz/commit/1aff12ba178870aa0c2a1c423c08790fdfb0eb4d))
* **server:** gate schedule delete/enable on task-write ([5eeb953](https://github.com/icholy/gritz/commit/5eeb9532a75efca86ec4ffe641f0286884316533))
* **webui:** reposition task sidebar status and toggle button ([31e413d](https://github.com/icholy/gritz/commit/31e413d54f8b39e3aca2cce03626898666799e11))


### Miscellaneous

* **deps:** update dependency lucide-react to v1.24.0 ([2af465c](https://github.com/icholy/gritz/commit/2af465c1ac5c603ab45a3f536fe5ffbb965d63c3))
* **deps:** update dependency vite to v8.1.4 ([1f6f61a](https://github.com/icholy/gritz/commit/1f6f61af52807d279e961fd0abeafb91ef04216c))
* **model:** assert Schedule.Task/Events with DeepEqual ([7061e84](https://github.com/icholy/gritz/commit/7061e84eb0826e05fd1bebbdc089a0c43fd5493f))
* **model:** move schedule instruction proto conversion into model ([dbf885a](https://github.com/icholy/gritz/commit/dbf885ac506e6107a0bb0b768237d165a5f1c61f))
* **model:** rename Instruction to ScheduleInstruction ([612c46e](https://github.com/icholy/gritz/commit/612c46e90b5ef628782c00e95e0fc3b197d320a7))
* **scheduler:** collapse fire's disable/advance into one if/else ([4c80955](https://github.com/icholy/gritz/commit/4c809556b581c418d07e99c1419d6bb5a9d5ee4f))
* **scheduler:** drive the tick tests through a moq'd Store ([246ee63](https://github.com/icholy/gritz/commit/246ee637d5b6bb9a929f9a58077747374ac4fecc))
* **scheduler:** inline task seeding and drop invalid-fire report event ([d1f0a20](https://github.com/icholy/gritz/commit/d1f0a20e3adedf5086b8d5adc6b9aa82b1044f71))
* **scheduler:** inline the tick test helpers at their call sites ([c435868](https://github.com/icholy/gritz/commit/c43586838dd28fc189a611a4db64e970ba4df322))
* **scheduler:** move schedule task/event mapping onto the model ([a8566a1](https://github.com/icholy/gritz/commit/a8566a1d889af0eed59a0338e3b48558d16cad3e))
* **scheduler:** use errgroup in the concurrent tick test ([1abbad9](https://github.com/icholy/gritz/commit/1abbad92d1659795118118cd122f72ee20a13f8b))
* **scheduler:** use wg.Go in the concurrent tick test ([9925e1c](https://github.com/icholy/gritz/commit/9925e1c120af7e8e6f1fcd888044da4571e9ac81))
* **schedules:** drop the unused version column ([fe69097](https://github.com/icholy/gritz/commit/fe69097a41e386657ab5e5f637e50aa787ec497b))
* **server:** always recompute next_run_at on enabled update ([78fdebf](https://github.com/icholy/gritz/commit/78fdebf743b384334898b269e21a2536d2f85ef5))
* **server:** clarify CreateSchedule enabled is explicit ([09c060e](https://github.com/icholy/gritz/commit/09c060efbc802fac125f312981f543b4a7d5acd7))
* **server:** inline schedule change notifications ([8e69d34](https://github.com/icholy/gritz/commit/8e69d346c99867643bb9b3bff0192fca5ffa26b2))
* **server:** use plain bool for CreateSchedule enabled ([f5142c6](https://github.com/icholy/gritz/commit/f5142c62b7135d6dc545f11f813732556c6a6769))
* **store:** add schedules table migration ([3a48965](https://github.com/icholy/gritz/commit/3a48965d180c39e20f800e9a0e56135211657dcd))
* **store:** group AdvanceSchedule params into a struct ([9993943](https://github.com/icholy/gritz/commit/99939433279b7f05b0883bfcf78b8defd77d4a51))
* **store:** use BIGSERIAL for schedules.id ([ee713b7](https://github.com/icholy/gritz/commit/ee713b7cb6a9381f5baf27e9f34d8a84bd253571))

## [2.14.1](https://github.com/icholy/gritz/compare/v2.14.0...v2.14.1) (2026-07-17)


### Miscellaneous

* **webui:** let task timeline fill the main pane width ([43f527e](https://github.com/icholy/gritz/commit/43f527e03363528822e010d41d7ed803a8859a6b))

## [2.14.0](https://github.com/icholy/gritz/compare/v2.13.1...v2.14.0) (2026-07-17)


### Features

* **webui:** redesign task page with collapsible sidebar layout ([71eb3aa](https://github.com/icholy/gritz/commit/71eb3aaff57d44d04d91d5a556c32dae76487d01))


### Bug Fixes

* **server:** rename task_logs SSE notification to task_events ([790b011](https://github.com/icholy/gritz/commit/790b011bc576399dedca5bfabe394879b0131994))


### Miscellaneous

* **deps:** update dependency prettier to v3.9.5 ([a928cb7](https://github.com/icholy/gritz/commit/a928cb76623bc4cd72830923257068e8fe7539b2))

## [2.13.1](https://github.com/icholy/gritz/compare/v2.13.0...v2.13.1) (2026-07-13)


### Miscellaneous

* **agent:** make name-setting line conditional in first-run brief ([bdd7453](https://github.com/icholy/gritz/commit/bdd74534a11e5e69f9ca8c0423b541ac416395e8))
* **agent:** render workspace prompt in how-to-work section ([d811a63](https://github.com/icholy/gritz/commit/d811a63dbae4cc721487edb36cc5f4593da9bb10))
* **agent:** render workspace prompt on first run only ([98f7bd0](https://github.com/icholy/gritz/commit/98f7bd05725a3cacc9d1689bcd95bced5cea0c65))
* regenerate taskstatus_string.go ([398d52c](https://github.com/icholy/gritz/commit/398d52c26af2875197210ea8ae628ce6b66a7884)), closes [#1443](https://github.com/icholy/gritz/issues/1443)

## [2.13.0](https://github.com/icholy/gritz/compare/v2.12.0...v2.13.0) (2026-07-13)


### Features

* **agent:** add NextEventToken config field ([8ae008f](https://github.com/icholy/gritz/commit/8ae008f97d5cc29b0e33381beb7da320c913b605))
* **agent:** add RenderBrief and Options.TaskDetails ([d28483a](https://github.com/icholy/gritz/commit/d28483ad8a016fe592bd00b9a7bbf498df280efe))
* **agent:** advance the event cursor after a successful run ([547f6f8](https://github.com/icholy/gritz/commit/547f6f8b437d1dd665ab92c1e39565524efc4b04))
* **agent:** driver fetches and injects first-run task brief ([23276c5](https://github.com/icholy/gritz/commit/23276c5ef4866719f058073dd2045f833bf3a1ca))
* **agent:** filter wake events server-side via the types RPC filter ([181ff41](https://github.com/icholy/gritz/commit/181ff4146c919ae105ff8ff2ae4eedc9fbadd63a))
* **agent:** inject wake events into the prompt ([a9625ce](https://github.com/icholy/gritz/commit/a9625ce912fb3526fb77c66f25dbf11cef64043d))
* **agent:** render task brief in first-run prompt branch ([05f00ae](https://github.com/icholy/gritz/commit/05f00aee53bd1f67aeab5f7923163f4536eed19e))
* **apiserver:** add types filter to ListEventsByTask RPC ([92cd8a8](https://github.com/icholy/gritz/commit/92cd8a8bb8db2b8f16a3d5de8bc7d88eb5f9c12a))
* **apiserver:** expose task namespace through proto and API ([ff943a7](https://github.com/icholy/gritz/commit/ff943a708cd5c0e0097c50fca1cce06c402e2105))
* **eventrouter:** partition rule matching and create by namespace ([7bcf481](https://github.com/icholy/gritz/commit/7bcf4816aa1139871551ba95f9afc9b3ceeb9617)), closes [#1317](https://github.com/icholy/gritz/issues/1317)
* **events:** persist source/type on ExternalPayload ([fef18f1](https://github.com/icholy/gritz/commit/fef18f14dcd8f1ddf3bb118bbe47aafc3ac106c4)), closes [#1410](https://github.com/icholy/gritz/issues/1410)
* **pagination:** expose whether more pages remain (More bool) ([5272387](https://github.com/icholy/gritz/commit/5272387c3d9f58a49052cc18e0ce2462f2e9dcba)), closes [#1389](https://github.com/icholy/gritz/issues/1389)
* **store:** surface task namespace on subscribed links ([1f447f3](https://github.com/icholy/gritz/commit/1f447f339ce249a24632ba7dea5485d2ab42e52d))
* **store:** thread task namespace through the store ([cc84fd4](https://github.com/icholy/gritz/commit/cc84fd497e178bc88e695d3fb0906caee5c02f51))
* **webui:** add task namespace field and badge ([afa24be](https://github.com/icholy/gritz/commit/afa24bebd24769fd644df87251fe036bf1e96f09))


### Bug Fixes

* **deps:** update aws-sdk-go-v2 monorepo ([d727f6b](https://github.com/icholy/gritz/commit/d727f6b505a0f0a39bf27aa020d4c233841bfbe4))
* **eventrouter:** include task_logs in no-wake notification ([1334088](https://github.com/icholy/gritz/commit/13340887cb04ecdf43c688b2006f0e9bfa38d758))


### Performance Improvements

* **store:** re-add partial keyset index for active tasks ([bab2111](https://github.com/icholy/gritz/commit/bab21110b9c4ee5323db0ab0f64d58abc1c5d564))


### Miscellaneous

* **agent:** add hybrid markdown event renderer ([b905abf](https://github.com/icholy/gritz/commit/b905abfa2224f0f84f8161d6e2148cc2da7384e9))
* **agent:** build event block with strings.Builder ([c0ce42e](https://github.com/icholy/gritz/commit/c0ce42ec6cc7b6f2280eb49f522bf344f088909d))
* **agent:** converge init/wake prompt into one skeleton ([a502c77](https://github.com/icholy/gritz/commit/a502c77862bbaca84d0fac03f3bb2f29b07f6df0))
* **agent:** drop blank line after external event header ([dc925cb](https://github.com/icholy/gritz/commit/dc925cb23d31f411b9e55d423968683d163b8fdd))
* **agent:** drop GetTaskDetails from driver first-run brief ([82cafb2](https://github.com/icholy/gritz/commit/82cafb2c06a7846fb374d21764ada23f2df4ce31))
* **agent:** extract prompt rendering into agentprompt package ([5b01e84](https://github.com/icholy/gritz/commit/5b01e84cd83e932cb5f2cdf9f5720beb4f03afd4))
* **agent:** flatten Options and share one event loop across init/wake prompts ([8a9ca00](https://github.com/icholy/gritz/commit/8a9ca00010714b7cb02389520e41b1d8b7c5b8aa))
* **agent:** inline external Type line with fmt.Sprintf ([fe65712](https://github.com/icholy/gritz/commit/fe65712c5b24098239170e9025f4127cb2c676b6))
* **agent:** inline the event types filter and stabilize RenderEvent ([358a5a4](https://github.com/icholy/gritz/commit/358a5a4fcadcc1f960947df06ddb3d3c0f3acc82))
* **agent:** marshal wake events inside the template ([6983de7](https://github.com/icholy/gritz/commit/6983de7fc6648c9e5dc2ef45ff23f2000a4c96ae))
* **agentmcp:** make get_my_task event-native ([89779e2](https://github.com/icholy/gritz/commit/89779e27d2d366e1aa40c196fb3aeba7e6d3fc24))
* **agent:** move brief header and framing into the template ([865e93d](https://github.com/icholy/gritz/commit/865e93dced3e50d1aa316bf39f312796d0c3d3ca))
* **agent:** polish first-run brief and drop dead bootstrap arm ([f006c46](https://github.com/icholy/gritz/commit/f006c46e1e436f8e63fc8894176f57a89e8efef0))
* **agent:** remove first-run brief driver tests ([7e14787](https://github.com/icholy/gritz/commit/7e14787ad647ac4862a8c1c3381b4115ed167f4c))
* **agent:** render brief via renderEvent + header/links helpers ([50c20db](https://github.com/icholy/gritz/commit/50c20dbd22cdf0e2dd84561127e4e1ea88a4b877))
* **agent:** render event stream as a flat list ([a7b398b](https://github.com/icholy/gritz/commit/a7b398be8d9fa0446742970a8ad9b6a228e01d5d))
* **agent:** render one event per template func call ([7bf3065](https://github.com/icholy/gritz/commit/7bf306522f637fe2d2ebeb7731cc3724fd3ae6ad))
* **agent:** render wake events via renderEvent markdown ([f4c090d](https://github.com/icholy/gritz/commit/f4c090de71f6924949f47bbd6ac1f554ee48f955))
* **agent:** reshape external event rendering into labeled fields ([b200b06](https://github.com/icholy/gritz/commit/b200b06aa74cc03b27db51509890530e783197f8))
* **agent:** restore blank line after external event header ([2a849c7](https://github.com/icholy/gritz/commit/2a849c77ef485ed616f4ecab81486ae36dd1c15d))
* **agent:** snapshot renderEvent output with goldens ([5b68d9e](https://github.com/icholy/gritz/commit/5b68d9ec83eb44b0976eeeb484036885f4f8f9df))
* **agent:** snapshot the rendered wake prompt with golden files ([0754bf2](https://github.com/icholy/gritz/commit/0754bf2dc09f75bcb5b4538ae4227ad29e9f5e7b))
* **agent:** take Render inputs via an Options struct ([0ba93f0](https://github.com/icholy/gritz/commit/0ba93f065f1c3d4408477d58a77c1ab14cd9fae3))
* **agent:** use external source verbatim in label ([aa5064e](https://github.com/icholy/gritz/commit/aa5064ee765f175430dae4bed711626c0315e879))
* **cli:** render task list header-only from ListTasks ([6adcc43](https://github.com/icholy/gritz/commit/6adcc43120531a4deda5b2613e8fdc49348e20f3))
* **eventrouter:** keep first-match-per-org for namespace routing ([f46157a](https://github.com/icholy/gritz/commit/f46157a14545df8e632e0d3209b8d5d7aeff26f3))
* fold gritz-implement into gritz-orchestrator skill ([76b8a26](https://github.com/icholy/gritz/commit/76b8a26430e2c73876d18372ef4e5d4d224fd4fa))
* **mcpserver:** make getTask event-native ([655ffb4](https://github.com/icholy/gritz/commit/655ffb4b741cbffad26fcfee755aa194ad124dd1))
* **n8n:** compose task details from primitives ([52cea8e](https://github.com/icholy/gritz/commit/52cea8ea90706ff35c6744f4a68b64bff9ff403c))
* pin pnpm to 11.11.0 to avoid broken 11.12.0 ([40fabec](https://github.com/icholy/gritz/commit/40fabecd7b4f9071f6f487f716a9749a21aadbe1))
* **proto:** remove GetTaskDetails RPC ([db0d66c](https://github.com/icholy/gritz/commit/db0d66c2ffe574c9fe671af4e4f2e35ce99a1a33))
* rewrite gritz-orchestrator to cover the full lifecycle ([114d10a](https://github.com/icholy/gritz/commit/114d10a385784f79f3ff7055eda3915f5f8b4eef))
* **runner:** update get_my_task RPC expectations ([ccbd0e8](https://github.com/icholy/gritz/commit/ccbd0e815c3adb8c2f23e6c5f7efce1e70742356))
* **store:** add tasks.namespace column ([68354ae](https://github.com/icholy/gritz/commit/68354aeaa00f20f32270d077ce8c46379fe8f058))
* track orchestrator work on a GitHub Project board ([19a9d67](https://github.com/icholy/gritz/commit/19a9d67fb9471c332b9ec55af5e90b1ff9587b92))
* **webui:** derive timeline source from persisted field ([e3902ef](https://github.com/icholy/gritz/commit/e3902efb7d59282a4d9682d466beb9ed3cbb15f7))
* **webui:** move task detail off GetTaskDetails to GetTask + ListLinks ([2278c3b](https://github.com/icholy/gritz/commit/2278c3bd16442b2d0f124599287ba014d35f7141))

## [2.12.0](https://github.com/icholy/gritz/compare/v2.11.0...v2.12.0) (2026-07-12)


### Features

* add generic details map to ExternalPayload ([a1fd80f](https://github.com/icholy/gritz/commit/a1fd80fccaecb57b7c2599168376a61b17644293))
* **apiserver:** gate TestEvent stub on OpOrgRead scope ([0cd1b61](https://github.com/icholy/gritz/commit/0cd1b61251c09ad67ad7a4b75adb79559dad895a))
* **apiserver:** implement TestEvent dry-run handler ([3d8d305](https://github.com/icholy/gritz/commit/3d8d30535c60e8eeaf6afd70c7d3de8c10c5d205))
* **apiserver:** pass archived filter through ListTasks handler ([410d4c8](https://github.com/icholy/gritz/commit/410d4c80469b184e83601f6f3641970a70d13c9e))
* **apiserver:** route fired test events for real ([23eb047](https://github.com/icholy/gritz/commit/23eb0474e86ec230ff4f07a9abbb994b5ca8e60c))
* **driver:** stamp run version on runner events ([d5f8066](https://github.com/icholy/gritz/commit/d5f8066abc529ae8668af65ad47887eeddb6db40))
* enrich PR review-comment events with code location ([5d2a921](https://github.com/icholy/gritz/commit/5d2a921c358839a7975d25d50cc874323f2ffb0e))
* **eventrouter:** add user attr to event schemas ([9ef5f9d](https://github.com/icholy/gritz/commit/9ef5f9d25d190edf2a291a4bcc158f7403ce2e70))
* **model:** align task version with run counter ([2d02fcf](https://github.com/icholy/gritz/commit/2d02fcf16244d1f9f7b8bb2969be1d643978d2ed))
* **pagination:** add generic keyset pagination package ([d130240](https://github.com/icholy/gritz/commit/d130240ef965674c144b20237e1db37dc99a80e8))
* **pagination:** add page fields to ListEventsByTask proto ([9f5d4fa](https://github.com/icholy/gritz/commit/9f5d4fa31b6816c1be02a0b5b579c9df316b41ba))
* **pagination:** add paged event store queries and ListEventsByTaskPage ([2d7d632](https://github.com/icholy/gritz/commit/2d7d632965c2ad15693d70d42fac08142e164f24))
* **pagination:** make List/Source/Page bidirectional ([1003166](https://github.com/icholy/gritz/commit/1003166cf81602d86ef8c956dca08a2c385384c3))
* **pagination:** page ListEventsByTask handler ([f559561](https://github.com/icholy/gritz/commit/f5595617fbf939b1a32caf75ca6420bf64dc04e5))
* **pagination:** paginate ListTasks server-side ([fb20a39](https://github.com/icholy/gritz/commit/fb20a399249d6495d6b62d25084810996731deb0))
* plumb InputEvent.Details through the event router ([5b4f26c](https://github.com/icholy/gritz/commit/5b4f26c94519880062b67750e9b49edef1e21e33))
* **proto:** add archived field to ListTasksRequest ([5804de0](https://github.com/icholy/gritz/commit/5804de07867f69e14567f7ad1250580a0682f98a))
* **proto:** add TestEvent RPC and messages ([1e7c76f](https://github.com/icholy/gritz/commit/1e7c76f6d97efe13c2902f47b0f15e69a4f737d1))
* **runner:** version-scope backstop failed events ([62be8d4](https://github.com/icholy/gritz/commit/62be8d4c561a9b7f54e1e698a0f0e9c0c50bac9b))
* stop registering default routing rules in producers ([7bd87af](https://github.com/icholy/gritz/commit/7bd87af50dd10bdeea2315443a0d0bf57b795a92))
* **store:** include archived tasks in ListTasksPage ([9ceb1f5](https://github.com/icholy/gritz/commit/9ceb1f5a9263ac3366cb1f2ae64d16f2780734d0))
* tee driver logs to /gritz/log in the sandbox ([a905d3e](https://github.com/icholy/gritz/commit/a905d3ec35757026583cf7acbafcb14907667d13))
* **webui:** add "Show archived" toggle to task list ([b96a46c](https://github.com/icholy/gritz/commit/b96a46cf51f532fe19af981f58e93847d0261748))
* **webui:** add first-page button and page number to pagination ([c82af7e](https://github.com/icholy/gritz/commit/c82af7ebd834b51f9340e94c5604b5493ed6b635))
* **webui:** add per-page size selector persisted to localstorage ([0c89eb9](https://github.com/icholy/gritz/commit/0c89eb9fa40920243da86c1ec7c3ea8231257651))
* **webui:** add TestEventForm for testing routing rules ([0868732](https://github.com/icholy/gritz/commit/0868732c00f673960c81d61d2a10b1129da9c782))
* **webui:** add useOrgLocalStorageBoolean hook ([033f4d8](https://github.com/icholy/gritz/commit/033f4d83069c30387b198720aa3076802f061732))
* **webui:** chat-style task timeline ([694c9be](https://github.com/icholy/gritz/commit/694c9becb7f7391576243429a493fac95fae6952))
* **webui:** follow task timeline with a bidirectional infinite query ([65726ef](https://github.com/icholy/gritz/commit/65726efd485d6c30e759dff4b394b505094d9815))
* **webui:** move label to the left of the archived toggle ([8d4c991](https://github.com/icholy/gritz/commit/8d4c991aef5ee58998d261264dbc37593d7b5796))
* **webui:** paginate task list with load more ([35af767](https://github.com/icholy/gritz/commit/35af767c75282b730446c07a98ce29015b362200))
* **webui:** render code location details on external events ([508abbd](https://github.com/icholy/gritz/commit/508abbd5eb87a56fc75be9ecd55cde7f9e8819f8))


### Bug Fixes

* **deps:** update aws-sdk-go-v2 monorepo ([221d990](https://github.com/icholy/gritz/commit/221d99096ffe82e06c4d2c935a489dcf49e7e906))
* use slog.DiscardHandler for DiscardDriverLog ([9225d88](https://github.com/icholy/gritz/commit/9225d88facffc7d1d055ac5fa896c1e5e4007758))
* **webui:** add unarchive button and move archived badge to status column ([9c79361](https://github.com/icholy/gritz/commit/9c793618f11bfd2bba31c72ef1592f6e1bcbcc51))
* **webui:** don't refetch timeline pages on SSE reconnect ([4f6e556](https://github.com/icholy/gritz/commit/4f6e556922719989fb0efdddae4fa4803885c559))
* **webui:** poll live-follow as a backstop for missed SSE signals ([7d20a71](https://github.com/icholy/gritz/commit/7d20a710c3ab671cfda3b9cfbcbc6246baa6adb2))
* **webui:** rename test-event route to avoid vitest glob collision ([ed50f35](https://github.com/icholy/gritz/commit/ed50f35c72a98a11e41e02f0c5c8e216cddaf5b1))
* **webui:** satisfy prettier and infinite-query input types ([d1b2f72](https://github.com/icholy/gritz/commit/d1b2f72e6642498409a7bd17cabb8d20088a807d))


### Miscellaneous

* add DriverLog.Stdout/Stderr tee methods ([c852b8d](https://github.com/icholy/gritz/commit/c852b8d38b826b5344765e736f8ec675585e81a4))
* **agent:** add ConfigStore type with delegating globals ([c765f6f](https://github.com/icholy/gritz/commit/c765f6f7431cf57afcca9c0cc5c4497e294cb3b2))
* **agent:** drive config IO through the Driver's ConfigStore ([290f873](https://github.com/icholy/gritz/commit/290f87309c3cb2feb613916fdf2a76b08dea69ad))
* **agent:** remove the ConfigDir global and dead Tar method ([655cb11](https://github.com/icholy/gritz/commit/655cb118ff2ea81c86b83fc085f43c128ea6a9a3))
* **apiserver:** append TestEvent matches into response directly ([71a8ff8](https://github.com/icholy/gritz/commit/71a8ff88e6d8f7550b4033106d90300dba88de0d))
* **apiserver:** collapse TestEvent tests into one sanity test ([43ef53f](https://github.com/icholy/gritz/commit/43ef53f181aa51caff2e165642281272fcdeb124))
* **apiserver:** preinit TestEvent attrs map ([609290b](https://github.com/icholy/gritz/commit/609290b997f2f67b3affe79fe3548aa98d7ea58b))
* **apiserver:** simplify TestEvent dry-run handler ([a3e135e](https://github.com/icholy/gritz/commit/a3e135e1c735ef44cf3a7160723790eb880d9986))
* assert full external+lifecycle payload slice in wake test ([554831c](https://github.com/icholy/gritz/commit/554831c5aae88ee1a9a473d65e1d18d9b013be6d))
* **atomicio:** add a perm parameter to WriteFile ([eca6355](https://github.com/icholy/gritz/commit/eca63554d6551b98c74088e7989f30b0e67f2bc0))
* bundle driver logger and sink into DriverLog ([458f6a2](https://github.com/icholy/gritz/commit/458f6a27eb0a43cb2c706cb5edbc2091e5d1e2fb))
* de-generify model.FilterPayloads to filter by type discriminator ([64f4d9b](https://github.com/icholy/gritz/commit/64f4d9b8e43bf8e01024829585d7cde2b2ae0f22))
* **deps:** update dependency flyctl to v0.4.64 ([2ed5d64](https://github.com/icholy/gritz/commit/2ed5d647b1e78888ead5f37fc4939c4385f7cbff))
* **deps:** update dependency lucide-react to v1.23.0 ([0658e64](https://github.com/icholy/gritz/commit/0658e64c5f7a56f937b787d42e9b6565d06e02ae))
* **deps:** update dependency npm:pnpm to v11.9.0 ([fd8adf7](https://github.com/icholy/gritz/commit/fd8adf70555985f7d9194f53ac73fe7f8c4aeab0))
* **deps:** update dependency prettier to v3.9.4 ([32651c8](https://github.com/icholy/gritz/commit/32651c89754cc601284ced6c919fdbd2bc59e3a6))
* **deps:** update dependency sops to v3.13.2 ([d92ab39](https://github.com/icholy/gritz/commit/d92ab3979f27a0cc20084b7eabe9d66fead4910f))
* **deps:** update dependency vite to v8.1.3 ([70047e7](https://github.com/icholy/gritz/commit/70047e7427ffed0238a38514b1457a3815aaa786))
* **deps:** update radix-ui-primitives monorepo ([e31d08b](https://github.com/icholy/gritz/commit/e31d08b88f044d0e4b7274a1d69ca0d43c6b4578))
* **deps:** update webui to TypeScript 7.0 ([6971265](https://github.com/icholy/gritz/commit/6971265edb7ebfb82a49d649cadfbadd87970b36))
* **driver:** assert runner events via mock extension ([3233e87](https://github.com/icholy/gritz/commit/3233e87b88ebd1175c11a0223205efb0e9123190))
* **driver:** pass task instead of response to run ([f248b1c](https://github.com/icholy/gritz/commit/f248b1c9e9d4c937be6e1346ec0856037872d9f8))
* drop ExternalPayload round-trip tests per review ([d179788](https://github.com/icholy/gritz/commit/d1797881615dc37cede209d352041aea3bcedcc3))
* enrich SubmitRunnerEvents log line for desync diagnosis ([a748071](https://github.com/icholy/gritz/commit/a7480719ca83a291d0943cb10421ac885c5f003a))
* **eventrouter:** add RouteMatch.ProtoRuleIndex helper ([c8dd5a2](https://github.com/icholy/gritz/commit/c8dd5a236367722bec8f0d57244480e1806f6449))
* **eventrouter:** drop orgFilter from Plan ([325a1a5](https://github.com/icholy/gritz/commit/325a1a5329a38eb7a179e83b8941ae00f21a5551))
* **eventrouter:** extract Apply from Route ([b716ef6](https://github.com/icholy/gritz/commit/b716ef628356a21bbd55ba735afcb65391c0888f))
* **eventrouter:** extract Plan from Route ([ed5a7d5](https://github.com/icholy/gritz/commit/ed5a7d5e96af054011f8caa98626a60dd1dc0bcd))
* **eventrouter:** flag default rule with RuleDefault bool ([961c509](https://github.com/icholy/gritz/commit/961c509fa1305d533a53ad8a7609d9d4889d68d9))
* **eventrouter:** remove dead default-rules registry API ([8687f3f](https://github.com/icholy/gritz/commit/8687f3f007034213120168254e0839221ba252f7))
* **eventrouter:** remove ruleless-org default fallback ([69e250e](https://github.com/icholy/gritz/commit/69e250e96a14c8753d7bcc48a5a81df68fedc4db))
* **eventrouter:** return full TestEventMatch from RouteMatch.Proto ([66047ed](https://github.com/icholy/gritz/commit/66047ed4d338edd2007bc6d58f8870caa02a336f))
* **eventrouter:** split RouteMatch literal across lines ([f4db997](https://github.com/icholy/gritz/commit/f4db9976a94e7a87bd4c6a54ca80390fc7ccbee1))
* **eventrouter:** use match fields directly in Route apply loop ([108f695](https://github.com/icholy/gritz/commit/108f695ea2d560114d2fa9aca8c4ac649ccc14a6))
* inline FilterPayloads calls into DeepEqual assertions ([4f30f97](https://github.com/icholy/gritz/commit/4f30f97ce8f96be4404faea5a2ad6f501107aad5))
* inline withLogSink helper into the two callers ([c02969b](https://github.com/icholy/gritz/commit/c02969bb8cd93b6f1e9ec8384a5d40e19f75762d))
* log tasks via slog.LogValuer instead of flat fields ([cf3790a](https://github.com/icholy/gritz/commit/cf3790a2a3d357de81475792d4341388a5fc5282))
* make DriverLog embed slog.Logger and require Log ([c309f52](https://github.com/icholy/gritz/commit/c309f52a913b6405b8a409f2f465daf5e93abcae))
* make FilterPayloads accept types as a variadic ([901edb1](https://github.com/icholy/gritz/commit/901edb1e5c7806d6aafb30ac4952289d1acce14c))
* **model:** split run-version scenarios into separate tests ([bfea3c1](https://github.com/icholy/gritz/commit/bfea3c1c3628790c696b03a10ed23a37e515a0ea))
* move config store and runner events proposals to implemented ([ba2a4c1](https://github.com/icholy/gritz/commit/ba2a4c136d00f19e3ef3d58c004d793e46de1a1c))
* move pr review-comment code location proposal to implemented ([93323d2](https://github.com/icholy/gritz/commit/93323d22917185790d0c744f4d3b1dd5d4c74da9))
* **pagination:** drop redundant pagination tests ([096a454](https://github.com/icholy/gritz/commit/096a4543ba63122f975608be3d2e85bfb71d3116))
* **pagination:** generate Source mock with moq, trim tests ([a556ffa](https://github.com/icholy/gritz/commit/a556ffafcdc78d18214cf436ce4b18cfdfc836db))
* **pagination:** keep NewMockSource name, inline row fixture ([767a38c](https://github.com/icholy/gritz/commit/767a38ce37deb8058d0979ca1654bd5af7fc8712))
* **pagination:** make Encode/Decode exported and Token-typed ([5e81cc5](https://github.com/icholy/gritz/commit/5e81cc54d4f6589a5409b7f2b1a9d4d58e729d76))
* **pagination:** migrate List to an options-struct API ([c388566](https://github.com/icholy/gritz/commit/c388566e1ee308ecd3a711066ac6c3d34c971d80))
* **pagination:** move mock builder to extension, use int cursor ([9f37bf6](https://github.com/icholy/gritz/commit/9f37bf699aa33c556e21a0a232af14d7aab8062a))
* **pagination:** pass an exported Token to Source.Query ([653f2ef](https://github.com/icholy/gritz/commit/653f2eff031ab4b9047519fbc9070997a122e8d8))
* **pagination:** rename Page tokens to Next/Prev, tidy tests ([6367b05](https://github.com/icholy/gritz/commit/6367b0562891f0239b345b2eb6185c6bf0eb4128))
* **pagination:** simplify ListTasks pagination test ([88559a8](https://github.com/icholy/gritz/commit/88559a81502e334b7e0fbb3529d4fb3fafc8c4a3))
* **pagination:** use testx.ExtractField in event handler tests ([d56a328](https://github.com/icholy/gritz/commit/d56a328ec1a5dd65b96901cabf49c7e03c2986d6))
* pass DriverLog through agent Options ([cfcf607](https://github.com/icholy/gritz/commit/cfcf607dcc3f037129b8adfed3a7fc2750c20d57))
* **proposals:** reject run-scoped-runner-events draft ([11c37be](https://github.com/icholy/gritz/commit/11c37be94d5c4fc249aa871cce2d4db99ce1ee49))
* rename task snapshot var to original ([fd21e44](https://github.com/icholy/gritz/commit/fd21e44babb16c28c6e8556a656a2fe70da63f5b))
* reuse call-log projections via moq extensions ([397eb32](https://github.com/icholy/gritz/commit/397eb324d2597115c0ebe61a6f630b02a7456726))
* run tests through gotestsum for readable output ([0eb104d](https://github.com/icholy/gritz/commit/0eb104d8aa7f415e43070072536f22d970089746))
* **runner:** name the sandbox config path via ConfigStore ([8863753](https://github.com/icholy/gritz/commit/8863753e92e6d202a619534a1c6b8a200c9c2555))
* **runner:** tighten TestRunnerLoad_VersionScopedBackstop doc comment ([4140315](https://github.com/icholy/gritz/commit/4140315b34ab2309b36c0a67370e4632b010d19b))
* **skills:** add generated-mock extension file convention ([eca0fb4](https://github.com/icholy/gritz/commit/eca0fb49ef1740a1f993774ee46b28806b3cddc0))
* **skills:** mock extensions must be general, not test-specific ([acb513b](https://github.com/icholy/gritz/commit/acb513b7aa86b455b8a50e34e355f5474a1fe8b8))
* skip backend tests on frontend-only PRs ([cf6474d](https://github.com/icholy/gritz/commit/cf6474d733bb318cbffb66c7541aa28d718be5f7))
* snapshot task via Clone instead of per-field locals ([dfb7019](https://github.com/icholy/gritz/commit/dfb7019003ede060ff82fa3a772c3c4ff649db45))
* **store:** drop partial predicate from keyset index ([e3e744c](https://github.com/icholy/gritz/commit/e3e744c82295efa2860fb823cd9ba905a2750b32))
* **store:** inline event test helpers, use testx.ExtractField ([7894d4d](https://github.com/icholy/gritz/commit/7894d4d15cb4c34b9e07a3493ea73f07443fe5c9))
* **store:** inline event types coercion into Query ([87d7dae](https://github.com/icholy/gritz/commit/87d7dae5d9cc4bbc28608b194062180a97a78f4f))
* **store:** inline task-creation helper, use testx.ExtractField ([f3e7036](https://github.com/icholy/gritz/commit/f3e7036cac093872830f68c4bb726cc2b1dfdd7e))
* **store:** repeat task-creation inline in each test ([e419a12](https://github.com/icholy/gritz/commit/e419a12cd76bf5bd5ec33c725d170f0403af76f3))
* **taskstate:** fold version round-trip into TestWriteRead ([9aab3ac](https://github.com/icholy/gritz/commit/9aab3ac17ab29e40c3fe97ef45bca9224c016d1d))
* thread DriverLog into agent implementations ([4bb1387](https://github.com/icholy/gritz/commit/4bb1387e52d15b660446ad82cc50f4e0e8a93e82))
* tighten FilterPayloads test assertions ([28e98ae](https://github.com/icholy/gritz/commit/28e98aefb525f568c039edf32f3728f4ca9b210f))
* track gotestsum as a go tool instead of go install ([4abbfc1](https://github.com/icholy/gritz/commit/4abbfc1c289fc7b230d35c172fff8bdc8f318e35))
* use cmp.Or for review-comment line fallback ([9868cb8](https://github.com/icholy/gritz/commit/9868cb839592ea8ddbbda315f518994cc391ab35))
* **webui:** back live-follow poll with usehooks-ts useInterval ([dd1e5f9](https://github.com/icholy/gritz/commit/dd1e5f96838445ddd91cae94447fd24ffcb3cbc6))
* **webui:** exclude typescript 7.0.2 from minimumReleaseAge policy ([7f6c37f](https://github.com/icholy/gritz/commit/7f6c37f81508c119c886bc56447533d322e9cc75))
* **webui:** fold matched rule into test-event results ([e21ff31](https://github.com/icholy/gritz/commit/e21ff31f6e1ae673bc837eb03396e2ab40238aa1))
* **webui:** make timeline followers an injected service ([98f28c5](https://github.com/icholy/gritz/commit/98f28c57e1f00b71c97984beb839d35a9f7675f7))
* **webui:** move event details below the event body ([2347c9a](https://github.com/icholy/gritz/commit/2347c9a183f341398312e3c53bc288a02809fa0e))
* **webui:** raise chunk size warning limit to 1500 kB ([1bd02ac](https://github.com/icholy/gritz/commit/1bd02ac8ca63ca37d9eb164b5f42cb7de6907207))
* **webui:** reformat with prettier 3.9 ([b341869](https://github.com/icholy/gritz/commit/b341869db4413508c90996dfa1b987c0c5973b39))
* **webui:** render event details as generic key/value pairs ([c993f80](https://github.com/icholy/gritz/commit/c993f80bde817b59a99b0bd5c0685b75c71da1d3))
* **webui:** resync reconnect by allow-list instead of exclusion ([934d4ae](https://github.com/icholy/gritz/commit/934d4aee281e9c2bb229e839cd577046d488f5f6))
* **webui:** run prettier on tasks.index.tsx ([a49c427](https://github.com/icholy/gritz/commit/a49c42717093c4c76e76e1f10b3d037beef66786))
* **webui:** use prev/next pagination instead of load more ([98f578d](https://github.com/icholy/gritz/commit/98f578d73ecb57a64647a0664d801e5b03ce39f3))

## [2.11.0](https://github.com/icholy/gritz/compare/v2.10.0...v2.11.0) (2026-07-08)


### Features

* add ListOrgIDsByGitHubInstallation store method ([7b685bc](https://github.com/icholy/gritz/commit/7b685bc98256d0cf930286a92464966116df63e8))
* add public flag to RoutingRule ([a4da159](https://github.com/icholy/gritz/commit/a4da159dc7321cb01b39e0f912ce753402dc4f4e))
* add public toggle to the routing rule editor ([098a3c6](https://github.com/icholy/gritz/commit/098a3c68f16598d2a480c0444aa65bb9c313038b))
* populate InputEvent.Orgs from GitHub App installation ([a34ee40](https://github.com/icholy/gritz/commit/a34ee4051db3d24ca14952179cfff3e7c4d6c6f4))
* populate InputEvent.Orgs from the Atlassian webhook org ([b68644e](https://github.com/icholy/gritz/commit/b68644e6ba9bbaba6f2cc76abdd9e1738f1e9036))
* replace ListRoutingRulesForUser with ListRoutingRulesForEvent ([d46b07b](https://github.com/icholy/gritz/commit/d46b07b795fb9612a301eb7a20cea4898166c4df))
* route non-member events via InputEvent.Orgs and Public rules ([ca0c2a2](https://github.com/icholy/gritz/commit/ca0c2a24482d46fd5b165de85925480166f64d9b))


### Bug Fixes

* **deps:** update aws-sdk-go-v2 monorepo ([24f6f45](https://github.com/icholy/gritz/commit/24f6f452c73c00f72f8ed8889da882922d8d59c4))
* **deps:** update module github.com/urfave/cli/v3 to v3.10.1 ([4d2d779](https://github.com/icholy/gritz/commit/4d2d779f264488d41c42512b528326c3e353883a))


### Miscellaneous

* **deps:** update dependency eslint to v10.6.0 ([5222048](https://github.com/icholy/gritz/commit/52220488e1329830e5a232da33e57545216fe55f))
* **deps:** update dependency flyctl to v0.4.62 ([2c40c99](https://github.com/icholy/gritz/commit/2c40c99221b2f567c18fe651d73458d6050706df))
* **deps:** update dependency flyctl to v0.4.63 ([8434e24](https://github.com/icholy/gritz/commit/8434e24872f6b2a6b27ed8f74ccae3d0d6db13f0))
* **deps:** update dependency globals to v17.7.0 ([fe2555f](https://github.com/icholy/gritz/commit/fe2555fd846d1b4f2934cadcc790f3255662181b))
* **deps:** update dependency lucide-react to v1.22.0 ([1b45068](https://github.com/icholy/gritz/commit/1b4506881308c9b9dbe9b1cd723a58ad9d014598))
* **deps:** update dependency typescript-eslint to v8.62.1 ([22a81fd](https://github.com/icholy/gritz/commit/22a81fdaf5e131729cae3b4298a571141a8e8037))
* **deps:** update tailwindcss monorepo to v4.3.2 ([6801ddb](https://github.com/icholy/gritz/commit/6801ddb9359e969a35d5494447aeda552a4bb147))
* **deps:** update tanstack-query monorepo to v5.101.2 ([61495c5](https://github.com/icholy/gritz/commit/61495c501aafbcf410721b5509c5ca35565d1e97))
* **eventrouter:** declare schema attributes inline per event type ([5c3ea94](https://github.com/icholy/gritz/commit/5c3ea94f093b57273cb7f05c97af4d64e0fca705))
* **githubserver:** inline wakeOnGritzPrefix into each schema ([b3a5109](https://github.com/icholy/gritz/commit/b3a5109e579e836c9dee56d99ea5cdae94b8591d))
* range over rule value instead of index in Route ([163a129](https://github.com/icholy/gritz/commit/163a1298d38893670a6384c7595ccddb089a6565))
* replace findOrgRules helper with testx.FindFunc ([354fbdf](https://github.com/icholy/gritz/commit/354fbdf821c6bc18a9ea3b089cc633783158d928))

## [2.10.0](https://github.com/icholy/gritz/compare/v2.9.0...v2.10.0) (2026-07-05)


### Features

* **routing:** self-describing attribute schema (AttrDef) ([cd74ed6](https://github.com/icholy/gritz/commit/cd74ed64236e97ec2d32c7744167b97e69595eff))


### Miscellaneous

* **eventrouter:** drop projection/factory helpers from routing-rule tests ([dcd7cd1](https://github.com/icholy/gritz/commit/dcd7cd1afea2e22fc2445f9dd00b1f2b9afe0008))
* **eventrouter:** remove legacy routing-rule translator ([b696b22](https://github.com/icholy/gritz/commit/b696b22d309ead03efd875a49f44e862d8835f12))
* **eventrouter:** trim redundant routing-rule tests ([798eb0f](https://github.com/icholy/gritz/commit/798eb0f1ccfa0130ea46d559d7560b52156fd1ee))
* move attribute-based event matching proposal to implemented ([efe1486](https://github.com/icholy/gritz/commit/efe148694386b48798358b538dd866eb50ed9378))

## [2.9.0](https://github.com/icholy/gritz/compare/v2.8.0...v2.9.0) (2026-07-05)


### Features

* **eventrouter2:** add attribute-based core matcher ([ccb5050](https://github.com/icholy/gritz/commit/ccb505092b272104a6e036cacf25902e8e51618f))
* **eventrouter2:** add event-type registry and rule validation ([ba62549](https://github.com/icholy/gritz/commit/ba625491f076051af5a9dc752aa2bf13bd74eeb0))
* **eventrouter2:** require registered event type and add default rules ([8531804](https://github.com/icholy/gritz/commit/85318048840f4e84314533aec512892ef83a23c2))
* **eventrouter2:** translate legacy rules to attribute conditions ([62fb223](https://github.com/icholy/gritz/commit/62fb223fcc707d9d51771de839b313dfb84598e9))
* **eventrouter:** populate inert event attrs from webhooks ([c81680a](https://github.com/icholy/gritz/commit/c81680a97722f34b9968b94310259da68bad1680))
* **eventrouter:** route via attribute-based matcher (translate-on-read) ([07185b4](https://github.com/icholy/gritz/commit/07185b42562af82e40677a5d61f5145dd1b85136))
* **observability:** attach org and task ids to traces and logs ([26b126e](https://github.com/icholy/gritz/commit/26b126ed5c6d64a67d07e6f9cb5d1b6827678878)), closes [#1053](https://github.com/icholy/gritz/issues/1053)
* **routing:** switch rules to attribute conditions (backend) ([934e583](https://github.com/icholy/gritz/commit/934e583dc3ee86b7998bac21dce915cf360fecbc))
* **server:** add GetEventTypes RPC exposing the event-type registry ([3457727](https://github.com/icholy/gritz/commit/345772790d4e34e715c6512790d06af131e521ca))
* **shell:** log rendezvous leg connect / established / teardown at info ([1434e50](https://github.com/icholy/gritz/commit/1434e50ca75c753c2aca5b7d010dd7cbdd83242c))
* **webui:** attribute-condition editor for routing rules ([46f8a4f](https://github.com/icholy/gritz/commit/46f8a4fa8043faf6d6eada782be6b113c3169cd0))
* **webui:** show full task name on hover via title attribute ([9304660](https://github.com/icholy/gritz/commit/9304660c416b421c76f0ef65180a8c36321c0f0c))
* **webui:** surface archive as an icon button beside the task menu ([37667bd](https://github.com/icholy/gritz/commit/37667bdda7036a1b65779e272e8a4b026a259b8e))


### Bug Fixes

* **otel:** enable honeycomb metrics ingestion ([330fc28](https://github.com/icholy/gritz/commit/330fc28bc10aaed7cb429b9fbe48ce42bdd614ce))
* **webui:** keep task header controls right-aligned on overflow ([5fc8262](https://github.com/icholy/gritz/commit/5fc8262b1f29453f2fb63bbbeaf923a76299a11a)), closes [#1230](https://github.com/icholy/gritz/issues/1230)
* **webui:** truncate task title on wide screens to keep header one line ([e7a5143](https://github.com/icholy/gritz/commit/e7a5143d413a52aac3a01166e9deff61a0d84430))
* **webui:** use pointer cursor on tab triggers ([8c663f6](https://github.com/icholy/gritz/commit/8c663f698991255b61e4cc1bc226b15ae3c3b12d))


### Miscellaneous

* **eventrouter2:** accumulate defaultRules during registration ([9b79d17](https://github.com/icholy/gritz/commit/9b79d17ac441d5e481a958e8c64af91a7070791d))
* **eventrouter2:** drop tautological registry tests ([a90e5ba](https://github.com/icholy/gritz/commit/a90e5baa6e96edf2b5bde4d9453d4adac4694ceb))
* **eventrouter2:** format registry entries multi-line ([3f1afb6](https://github.com/icholy/gritz/commit/3f1afb6496456b0f3429521c50ac978736cf31e3))
* **eventrouter2:** group registry vars in a single block ([28d96f8](https://github.com/icholy/gritz/commit/28d96f892531043884fcaaab606fd6fbce60cb08))
* **eventrouter2:** index registry by key and simplify Validate ([73c0ffe](https://github.com/icholy/gritz/commit/73c0ffec008a8e8f7de9fc82a59a00f8304caece))
* **eventrouter2:** init index map in NewSchemaRegistry ([634d6df](https://github.com/icholy/gritz/commit/634d6df2f0af2ee24cef2c16a2dd466f8c536cda))
* **eventrouter2:** make condition matching a method on Condition ([6c0a988](https://github.com/icholy/gritz/commit/6c0a9882e679108bbb2bb74315828937c72031b3))
* **eventrouter2:** make MatchRule a method on RoutingRule ([f734d7f](https://github.com/icholy/gritz/commit/f734d7f475e518703d4e34252c021d7c68cd6420))
* **eventrouter2:** operate on model.RoutingRule, drop wrapper types ([4d9f290](https://github.com/icholy/gritz/commit/4d9f290e63a2346d37340629b2d02914f320c328))
* **eventrouter2:** producers register via registerSchemas(reg) ([ca3139a](https://github.com/icholy/gritz/commit/ca3139ab935feda3c5f317a55d3bd13e70cc5904))
* **eventrouter2:** register event-type schemas from producers ([578cbc6](https://github.com/icholy/gritz/commit/578cbc635b2c0d1c00775d09bc30f4209859037e))
* **eventrouter2:** register fixtures per test, drop helper ([4ad9540](https://github.com/icholy/gritz/commit/4ad95401146f8002dea4315a327d06298de04fe7))
* **eventrouter2:** registry as an explicit SchemaRegistry type ([ef2e9c6](https://github.com/icholy/gritz/commit/ef2e9c6a26175d4d5f3597d2889d229428a39acc))
* **eventrouter2:** rename RegisteredEventTypes to EventTypes ([f2cdfcf](https://github.com/icholy/gritz/commit/f2cdfcf50dd4cbcae8e4e1948f3045817dbe888a))
* **eventrouter2:** rename registeredEventTypes var to eventTypes ([998cd21](https://github.com/icholy/gritz/commit/998cd21d0e23ad5f748c54183b8358cc9918cbb6))
* **eventrouter2:** use gotest.tools assert in schema tests ([3b5afd0](https://github.com/icholy/gritz/commit/3b5afd06f267c09f80c0aa8a3465ae99a7e82f9e))
* **eventrouter:** inline mention attr at construction sites ([6446de3](https://github.com/icholy/gritz/commit/6446de3aa9e0957ff59b5cffe6b0ffbe5463470b))
* **eventrouter:** merge eventrouter2 into eventrouter ([7cc98bc](https://github.com/icholy/gritz/commit/7cc98bc9eb0109c2998b565ff439ae1154914e08))
* **eventrouter:** move mention extraction into domain packages ([9630501](https://github.com/icholy/gritz/commit/9630501babc1b09526b934a39ee7f61671bdb260))
* **observability:** drop context logger from driver and runner ([6a53d2c](https://github.com/icholy/gritz/commit/6a53d2c82c674f920bb0aa6e536dad22f510a3e5))
* **observability:** drop logctx handler test ([ea5c7fa](https://github.com/icholy/gritz/commit/ea5c7fadc0057962304d18e8857a99728714c8c8))
* **store:** consolidate routing-rule decode tests into one table-driven test ([eb6650b](https://github.com/icholy/gritz/commit/eb6650b2d21c8288067fa7c93fe26fe4e3a6465b))

## [2.8.0](https://github.com/icholy/gritz/compare/v2.7.0...v2.8.0) (2026-07-05)


### Features

* **outbox:** adopt durable outbox for runner events ([#1205](https://github.com/icholy/gritz/issues/1205)) ([28970c1](https://github.com/icholy/gritz/commit/28970c194116ad4bef4a924ef4a9a97713b6b2e7))
* **webui:** add overflow actions menu to task page ([ebc6180](https://github.com/icholy/gritz/commit/ebc6180f13522b44e511f924072ee84240033a75))
* **webui:** deep-link task page panels via ?tab= search param ([#1210](https://github.com/icholy/gritz/issues/1210)) ([e367979](https://github.com/icholy/gritz/commit/e3679790f8ede9be2d84bf9fdb6761e5b28f3eca))
* **webui:** move cancel action into task overflow menu ([24e8ff6](https://github.com/icholy/gritz/commit/24e8ff6206d0d5c3650f89920ec2d8099959898a))
* **webui:** move restart action into task overflow menu ([aab0a8c](https://github.com/icholy/gritz/commit/aab0a8c6c87ca764e62dc4b43778f816d23b3cb2))
* **webui:** move task tabs into header beside actions menu ([2b29574](https://github.com/icholy/gritz/commit/2b29574024ad2ef84b8c8f0500b4e86744ed31c4)), closes [#1215](https://github.com/icholy/gritz/issues/1215)


### Bug Fixes

* **runner:** crash on durable store write failure ([e6dd3ff](https://github.com/icholy/gritz/commit/e6dd3ffbe9d98a639dcb0521ccf266fbf68a01a1))
* **webui:** align add instruction send button with composer input ([bba7eb7](https://github.com/icholy/gritz/commit/bba7eb77f62d0f5d3e04167e8d0ed4c6439ac666)), closes [#1005](https://github.com/icholy/gritz/issues/1005)
* **webui:** tidy task overflow menu layout ([e90f562](https://github.com/icholy/gritz/commit/e90f56230f08207729e6faa737debc66e20f65cb))


### Miscellaneous

* adopt testx.ExtractField for single-field call-log asserts ([#1211](https://github.com/icholy/gritz/issues/1211)) ([3d46e19](https://github.com/icholy/gritz/commit/3d46e198a0bb5a68e5394bf0a6b777a2c8720075))
* **eventrouter:** extract FilterPayloads results into variables ([ea8f1f3](https://github.com/icholy/gritz/commit/ea8f1f30c0ae269ee671981f0688ef4ea816561a))
* **eventrouter:** use FilterPayloads for external/restarted tally ([88e8991](https://github.com/icholy/gritz/commit/88e899122775232ac627dccd83b7315f33d77477))
* **model:** add FilterPayloads and adopt it in eventrouter tests ([a2ccd2a](https://github.com/icholy/gritz/commit/a2ccd2a3c0e79cab7c7f556588456dd9397d303c))
* **proposal:** reuse shipped generic outbox in server-side-taskstate ([72dc231](https://github.com/icholy/gritz/commit/72dc2317e9f416e1b3f95b85f00226856e400391))
* **proposals:** tidy up draft directory ([#1213](https://github.com/icholy/gritz/issues/1213)) ([9f8d02e](https://github.com/icholy/gritz/commit/9f8d02e423524b37bf1512f1ee77240f01bbd7a5))
* **runner:** default Fatal to no-op so die calls it directly ([951a6bd](https://github.com/icholy/gritz/commit/951a6bdbbdbe20a892594ba62352d25278e5f595))
* **runner:** inline event literal at enqueue sites ([ef68828](https://github.com/icholy/gritz/commit/ef688282e2dd5bf5704ade2e3f8d5361d6c761a8))
* **runner:** rename cancelCause to fatal ([1d5dcc0](https://github.com/icholy/gritz/commit/1d5dcc0be025337612c20155e8010743a8882127))
* **runner:** rename fatal cancel func to cancel ([53a2ece](https://github.com/icholy/gritz/commit/53a2eced53c63cda1028fd178824c78ba3cccb09))
* **runner:** rename FatalStoreError to FatalError ([9bb562d](https://github.com/icholy/gritz/commit/9bb562d4327eece6ad07dac507cebb9fb89ca8ea))
* **runner:** use moq StoreMock for outbox store failure injection ([1456402](https://github.com/icholy/gritz/commit/14564024377b4a53f7a85d321360f5151fb8ea34))
* **testx:** add ExtractField helper for moq call-log arguments ([#1206](https://github.com/icholy/gritz/issues/1206)) ([2ec87be](https://github.com/icholy/gritz/commit/2ec87bef3c22b4d6a8f591559aa1d2c88d73e5d0))
* **webui:** format dropdown-menu with prettier ([47f8259](https://github.com/icholy/gritz/commit/47f825990ff90deb2bc83c7879523671118ff746))

## [2.7.0](https://github.com/icholy/gritz/compare/v2.6.0...v2.7.0) (2026-07-04)


### Features

* **cmpx:** add OnlyFields inverse of cmpopts.IgnoreFields ([#1178](https://github.com/icholy/gritz/issues/1178)) ([e69a5e1](https://github.com/icholy/gritz/commit/e69a5e18bd00660590d1332eb2b4176e78ebc50f))
* **dev:** add dummy-error workspace to dev runner ([#1183](https://github.com/icholy/gritz/issues/1183)) ([c463e4e](https://github.com/icholy/gritz/commit/c463e4e1e7be9ea170d28cfb85ac211484f568c7))
* **events:** carry failure reason on sandbox lifecycle events ([#1172](https://github.com/icholy/gritz/issues/1172)) ([56a033c](https://github.com/icholy/gritz/commit/56a033cee14d4bfee50f832d048e695de2ae9d13))
* in-browser task shell on the task detail page ([#1154](https://github.com/icholy/gritz/issues/1154)) ([fd8349e](https://github.com/icholy/gritz/commit/fd8349e6857a86a495633c47700d02adc00a08b0))
* **mcpbridge:** add "all" option to channel_mute ([#1175](https://github.com/icholy/gritz/issues/1175)) ([705eec7](https://github.com/icholy/gritz/commit/705eec79f5f4bbd7eead643812a6a91eb0376253))
* **mcpbridge:** channel_mute / channel_unmute / channel_muted tools ([#1162](https://github.com/icholy/gritz/issues/1162)) ([bda33bb](https://github.com/icholy/gritz/commit/bda33bba23ae3678b2d7579c0ca94b80d6849af4))
* **moqassert:** add package for asserting on moq call logs ([#1177](https://github.com/icholy/gritz/issues/1177)) ([c3faa71](https://github.com/icholy/gritz/commit/c3faa7120d47deecef5187386e64dcec31a58ac1))
* **outbox:** add durable outbox store interface and filesystem implementation ([#1188](https://github.com/icholy/gritz/issues/1188)) ([674214b](https://github.com/icholy/gritz/commit/674214b8ad152fa3dd5e5b5c37ebf35c3f3a3fc4))
* **outbox:** add generic outbox delivery engine ([#1200](https://github.com/icholy/gritz/issues/1200)) ([f63399d](https://github.com/icholy/gritz/commit/f63399d2fa915a68104036e356d12f7e85e5377c))
* **shellserver:** add active shell sessions metric ([#1168](https://github.com/icholy/gritz/issues/1168)) ([02c86b9](https://github.com/icholy/gritz/commit/02c86b934c3cbd2c14a44cb429f4f5201ea09f16))
* **shellserver:** add idle timeout to debug shell relay ([#1191](https://github.com/icholy/gritz/issues/1191)) ([d1227b0](https://github.com/icholy/gritz/commit/d1227b0554f1bba72050b0c9cb53747c5f8d3750))
* **webui:** add read-only Links tab to task detail page ([#1195](https://github.com/icholy/gritz/issues/1195)) ([89f2530](https://github.com/icholy/gritz/commit/89f253069adb55c095e34bf1ecbe5d0d99e586b0))
* **webui:** make task shell an in-page tab ([#1184](https://github.com/icholy/gritz/issues/1184)) ([3fb99a3](https://github.com/icholy/gritz/commit/3fb99a39a7ba6726ead4c7d6a92f658dcc90e4ce))
* **gritzclient:** add retry with backoff to gRPC client ([#1201](https://github.com/icholy/gritz/issues/1201)) ([4312bbe](https://github.com/icholy/gritz/commit/4312bbeb270bcb34e9b48931124b41b9e60c7315))


### Bug Fixes

* close the operator shell leg with CloseNow to avoid an exit hang ([#1149](https://github.com/icholy/gritz/issues/1149)) ([212760a](https://github.com/icholy/gritz/commit/212760a4b3982e1ebcc8b7535e50e7dd2b2fa883)), closes [#1144](https://github.com/icholy/gritz/issues/1144)
* **server:** return 404 on wrong-org shell attach ([#1190](https://github.com/icholy/gritz/issues/1190)) ([4c4c377](https://github.com/icholy/gritz/commit/4c4c377b1dcd10c1754bcfea8ed4e19fcbbd8bd7))
* **shell:** reap sandbox when operator disconnects from reverse shell ([#1182](https://github.com/icholy/gritz/issues/1182)) ([9928f09](https://github.com/icholy/gritz/commit/9928f091cf1773b5f2909a9aa8abf29b46c7cf53))
* **shell:** tear down reverse shell on driver SIGTERM ([#1164](https://github.com/icholy/gritz/issues/1164)) ([b893f85](https://github.com/icholy/gritz/commit/b893f85218b9fc44208bee0f8505ebae0812abb1))


### Miscellaneous

* add dummy runner to local dev stack ([#1155](https://github.com/icholy/gritz/issues/1155)) ([d60d5bc](https://github.com/icholy/gritz/commit/d60d5bcbff600ea82ad904bdb148b6e5a078f03c))
* add Implementation Plan section to proposal skill ([#1176](https://github.com/icholy/gritz/issues/1176)) ([3099f66](https://github.com/icholy/gritz/commit/3099f661f72b99e6d4b52cd6a20eaca06ff1e5d9))
* add internal/x/mcpx for shared MCP result helpers ([#1192](https://github.com/icholy/gritz/issues/1192)) ([f5bf7cf](https://github.com/icholy/gritz/commit/f5bf7cf80d5d9f8bd5ff7ecf91c8d875e3bea133))
* add mcptest package and use it in mcpbridge tests ([#1189](https://github.com/icholy/gritz/issues/1189)) ([6a6725c](https://github.com/icholy/gritz/commit/6a6725c517963a4487c30bcad8df3481f1f71cc0))
* add moq and no-helper rules to testing skill ([#1163](https://github.com/icholy/gritz/issues/1163)) ([d8c14a3](https://github.com/icholy/gritz/commit/d8c14a333f0024cddb4d498d309d64eb1e5c2107))
* add gritz-implement skill ([#1186](https://github.com/icholy/gritz/issues/1186)) ([1bffff8](https://github.com/icholy/gritz/commit/1bffff8b072ef225614e8beaff67820466e076cc))
* collapse field-by-field named-struct asserts to whole-value DeepEqual ([#1203](https://github.com/icholy/gritz/issues/1203)) ([125d277](https://github.com/icholy/gritz/commit/125d27742a0512c58fc74233bd20bad04b3d74d7))
* enable standard golangci-lint linters and fix findings ([#1173](https://github.com/icholy/gritz/issues/1173)) ([99ada0b](https://github.com/icholy/gritz/commit/99ada0b9d7faf3607a40878d308ff8313c581210))
* enforce slog "err" key with sloglint ([#1171](https://github.com/icholy/gritz/issues/1171)) ([bffa878](https://github.com/icholy/gritz/commit/bffa8780a1ad322d9db73328696f7d3a2983b924))
* experiment — whole-value DeepEqual call-log assertions ([#1198](https://github.com/icholy/gritz/issues/1198)) ([01e1225](https://github.com/icholy/gritz/commit/01e1225d424464727e216378456bcdf076b86909))
* **mcp:** adopt mcptest helpers and testing conventions ([#1194](https://github.com/icholy/gritz/issues/1194)) ([2abc045](https://github.com/icholy/gritz/commit/2abc0456088ed75c2169d55f04e38238dec1e18b))
* **mcpbridge:** use moqassert and cmpx for channel-sender assertions ([#1181](https://github.com/icholy/gritz/issues/1181)) ([7c049b3](https://github.com/icholy/gritz/commit/7c049b365b8bbd7d58d437ee4905da9012abc95a))
* migrate moq call-count assertions to cmp.Len ([#1197](https://github.com/icholy/gritz/issues/1197)) ([2b9947e](https://github.com/icholy/gritz/commit/2b9947e581e278c26746a62064186667ceea326e))
* relay PR feedback to the task in gritz-implement skill ([#1193](https://github.com/icholy/gritz/issues/1193)) ([99dc956](https://github.com/icholy/gritz/commit/99dc956bb13210ec71d43067d4ecdb5a44f1b3ac))
* return provisioned user from Provision ([#1169](https://github.com/icholy/gritz/issues/1169)) ([163e3e1](https://github.com/icholy/gritz/commit/163e3e1b55b09293691b3794d9e4035fb3f2fa64))
* **shell:** tear down reverse shell via Cmd.Cancel/WaitDelay ([#1167](https://github.com/icholy/gritz/issues/1167)) ([b33e9df](https://github.com/icholy/gritz/commit/b33e9df6923bf0b0185a09fd347b95136e29eaad))
* **testx:** replace moqassert with generic testx.At helper ([#1185](https://github.com/icholy/gritz/issues/1185)) ([8bf2a61](https://github.com/icholy/gritz/commit/8bf2a61cd00feaeacd304791317574641016ceaf))

## [2.6.0](https://github.com/icholy/gritz/compare/v2.5.1...v2.6.0) (2026-07-03)


### Features

* add C2 shell rendezvous relay ([#1118](https://github.com/icholy/gritz/issues/1118)) ([df17327](https://github.com/icholy/gritz/commit/df17327ca0b2382e9748f6ce20a34a3c320e3681))
* add driver-side debug shell (runShell) ([#1123](https://github.com/icholy/gritz/issues/1123)) ([4fb3229](https://github.com/icholy/gritz/commit/4fb3229a3ca0ce359651469e3eecc286f0a4da54))
* add OpenShell RPC for debug shells ([#1124](https://github.com/icholy/gritz/issues/1124)) ([1c5b6ac](https://github.com/icholy/gritz/commit/1c5b6acf007d14605468bb7cee3fe323eb990c9b))
* add shell_session field to Task ([#1114](https://github.com/icholy/gritz/issues/1114)) ([5f48cc9](https://github.com/icholy/gritz/commit/5f48cc9d26fce57781511ece624ab473610a0ee4))
* clear shell_session when the shell rendezvous ends ([#1138](https://github.com/icholy/gritz/issues/1138)) ([e97eb3b](https://github.com/icholy/gritz/commit/e97eb3bde85e134c7ce63c5cf426e49c29444665))
* fork driver into debug shell on shell_session ([#1125](https://github.com/icholy/gritz/issues/1125)) ([ead1e9d](https://github.com/icholy/gritz/commit/ead1e9db7b517f5026651f8144b8a767ceeafb7b))
* reimplement gritz shell against the server ([#1127](https://github.com/icholy/gritz/issues/1127)) ([4d4350d](https://github.com/icholy/gritz/commit/4d4350d9a1803f24fee396319f3fd8a66a425474))


### Bug Fixes

* bind the driver reverse-shell leg to the session's task ([#1140](https://github.com/icholy/gritz/issues/1140)) ([05c428e](https://github.com/icholy/gritz/commit/05c428e4a549cd3f8b1f8ca86e60a0256af61c38))
* raise websocket read limit on all debug-shell legs ([#1134](https://github.com/icholy/gritz/issues/1134)) ([e1e612e](https://github.com/icholy/gritz/commit/e1e612e0bac4097c4c916cb546aa35f781fcf532))
* **webui:** remove redundant auto-archive deadline text ([#1117](https://github.com/icholy/gritz/issues/1117)) ([bf8842e](https://github.com/icholy/gritz/commit/bf8842e3f145bad0683f6c6a85f8ec4d8b5dbf1d))


### Miscellaneous

* carry shell session id as a query param ([#1137](https://github.com/icholy/gritz/issues/1137)) ([c31259e](https://github.com/icholy/gritz/commit/c31259eff44fc0601586c146764626233b6cc4dc))
* consolidate debug shell core into internal/shell ([#1131](https://github.com/icholy/gritz/issues/1131)) ([7bb9032](https://github.com/icholy/gritz/commit/7bb903277bdddad6032c0659516233c0b7e1474b))
* correct internal/proto note (checked in, not gitignored) ([#1116](https://github.com/icholy/gritz/issues/1116)) ([1c282bd](https://github.com/icholy/gritz/commit/1c282bd37674bc27b8565890abec17461fe6dfbb))
* **deps:** update dependency @bufbuild/protobuf to v2.12.1 ([#1129](https://github.com/icholy/gritz/issues/1129)) ([84d1252](https://github.com/icholy/gritz/commit/84d12524fecc6ac654cc8e96a955a7e62665a13d))
* **deps:** update dependency @bufbuild/protoc-gen-es to v2.12.1 ([#1130](https://github.com/icholy/gritz/issues/1130)) ([e9a8da0](https://github.com/icholy/gritz/commit/e9a8da035aa5fd3e604333b5cb9d63aa72838180))
* **deps:** update dependency @vitejs/plugin-react to v6.0.3 ([#1132](https://github.com/icholy/gritz/issues/1132)) ([40187f9](https://github.com/icholy/gritz/commit/40187f97fe5dd9fe1bcede9c3a3b951942156d45))
* **deps:** update dependency flyctl to v0.4.61 ([#1135](https://github.com/icholy/gritz/issues/1135)) ([05bddf6](https://github.com/icholy/gritz/commit/05bddf6804a4662b6f501d0221c44b9c3840ceea))
* **deps:** update module golang.org/x/tools to v0.47.0 ([#1128](https://github.com/icholy/gritz/issues/1128)) ([978e2a9](https://github.com/icholy/gritz/commit/978e2a97acdad960b3a7bda5da897d1fa4ade866))
* **lambdamicrovm:** correct the create-microvm-image recipe ([5fc3a09](https://github.com/icholy/gritz/commit/5fc3a091c68b9f800b3398d7dfea64ca35afe182))
* move shellwire under internal/shell ([#1133](https://github.com/icholy/gritz/issues/1133)) ([0b5d42a](https://github.com/icholy/gritz/commit/0b5d42a1872fe260b2e8d4f8a58066e192dee809))
* replace C2/botnet analogy with neutral control-plane terms ([#1122](https://github.com/icholy/gritz/issues/1122)) ([433de88](https://github.com/icholy/gritz/commit/433de88a7038ebbf9039adfbfb23c2ae4ef2e8b6))
* split shellrelay into a leg-agnostic Session and server-owned registry ([#1136](https://github.com/icholy/gritz/issues/1136)) ([8eced10](https://github.com/icholy/gritz/commit/8eced10e833ff6b43dc2529855ef22054bb23765))
* use options structs for shell and shellserver APIs ([#1139](https://github.com/icholy/gritz/issues/1139)) ([89185f8](https://github.com/icholy/gritz/commit/89185f83f4b3549460b2a50f398005015f341fd2))

## [2.5.1](https://github.com/icholy/gritz/compare/v2.5.0...v2.5.1) (2026-07-01)


### Bug Fixes

* **runner:** keep supervise on the runner's root context ([#1103](https://github.com/icholy/gritz/issues/1103)) ([78afecd](https://github.com/icholy/gritz/commit/78afecd6a1a3d83f42337ebd08ec61673e8ab846))

## [2.5.0](https://github.com/icholy/gritz/compare/v2.4.0...v2.5.0) (2026-07-01)


### Features

* add notify command for system notifications ([#1026](https://github.com/icholy/gritz/issues/1026)) ([5536efb](https://github.com/icholy/gritz/commit/5536efb2309f8d5a2d5731798fcaeaf10b386748))
* **awsmicrovm:** add CreateMicrovmAuthToken and proxy request helper ([#1082](https://github.com/icholy/gritz/issues/1082)) ([4c28245](https://github.com/icholy/gritz/commit/4c28245fa139b1b0bc1ad4391df5c43567948ba7))
* **awsmicrovm:** add general-purpose AWS Lambda MicroVMs package ([#1079](https://github.com/icholy/gritz/issues/1079)) ([dbcaa39](https://github.com/icholy/gritz/commit/dbcaa39e0f204af00bf805820dcebb750ad7e10d))
* **awsmicrovm:** add SuspendMicrovm and ResumeMicrovm ([#1084](https://github.com/icholy/gritz/issues/1084)) ([c9d8d3b](https://github.com/icholy/gritz/commit/c9d8d3ba3f1431b6e40279ce77afcbd2410b364f))
* **awsmicrovm:** add typed APIError and IsNotFound ([#1080](https://github.com/icholy/gritz/issues/1080)) ([b57dd98](https://github.com/icholy/gritz/commit/b57dd98ba8de05a0c4ade9eefef6b06aa9537950))
* **runner:** add lambda-microvm backend with runner-driven SSE lifecycle ([#1087](https://github.com/icholy/gritz/issues/1087)) ([640bf5d](https://github.com/icholy/gritz/commit/640bf5d4f5046c72624725b1661cdf20574facb8))
* **runner:** add taskstate store package ([#1077](https://github.com/icholy/gritz/issues/1077)) ([25fa9a9](https://github.com/icholy/gritz/commit/25fa9a98b539b931fa0a2874b51fbee52864d2a8))
* **runner:** per-handle Backend.Wait for task-oriented exit observation ([#1098](https://github.com/icholy/gritz/issues/1098)) ([4d6206c](https://github.com/icholy/gritz/commit/4d6206c553971178a725e4b39163605321ce7e69))
* **webui:** view and edit auto_archive on the task page ([#1102](https://github.com/icholy/gritz/issues/1102)) ([5a2f40a](https://github.com/icholy/gritz/commit/5a2f40a42219ec7988ed8452ad80596902e4b059)), closes [#1095](https://github.com/icholy/gritz/issues/1095)


### Bug Fixes

* **agentmcp:** remove auto_archive control from update_my_task ([#1096](https://github.com/icholy/gritz/issues/1096)) ([aeb23b7](https://github.com/icholy/gritz/commit/aeb23b7aee7b1772d60173b314ea58bb70745d22)), closes [#1094](https://github.com/icholy/gritz/issues/1094)
* **archiver:** pin auto-archive deadline comparison to UTC ([#1093](https://github.com/icholy/gritz/issues/1093)) ([0eeb3f7](https://github.com/icholy/gritz/commit/0eeb3f7af5d0a1f481ac2173e5f912e4d8af2150))
* **awsmicrovm:** add /ready + /validate build hooks and correct the image recipe ([#1101](https://github.com/icholy/gritz/issues/1101)) ([a8c42bb](https://github.com/icholy/gritz/commit/a8c42bb88b8a9093502dbece1111846d63d2e92a))
* **awsmicrovm:** align client with the real lambda-microvms API ([4038f6d](https://github.com/icholy/gritz/commit/4038f6d1423883ccfb1029b48d6b366245c68437))
* **lambdamicrovm:** launch with an ingress connector so the shim is reachable ([#1099](https://github.com/icholy/gritz/issues/1099)) ([512434d](https://github.com/icholy/gritz/commit/512434d07997d40458805d5f58d087d2ab0f2b01))
* **microvmshim:** serve AWS hooks and the gritz control surface on separate ports ([#1100](https://github.com/icholy/gritz/issues/1100)) ([565c747](https://github.com/icholy/gritz/commit/565c747c15e4c20fa160ce380e2bd4e3b98bb294))


### Miscellaneous

* **deps:** update dependency @tanstack/react-router to v1.170.16 ([#1085](https://github.com/icholy/gritz/issues/1085)) ([fef52db](https://github.com/icholy/gritz/commit/fef52dbbc7170f6c020956bb218e3638dc50b0bb))
* **deps:** update dependency typescript-eslint to v8.62.0 ([#1090](https://github.com/icholy/gritz/issues/1090)) ([2d55903](https://github.com/icholy/gritz/commit/2d55903d89a03965cee9885911abf31e7e263b88))
* **deps:** update tanstack-query monorepo to v5.101.0 ([#1086](https://github.com/icholy/gritz/issues/1086)) ([eab29d2](https://github.com/icholy/gritz/commit/eab29d2695426404d84bc5958cf79bf7e3248628))
* **runner:** make taskstate the source of truth for sandbox handles ([#1078](https://github.com/icholy/gritz/issues/1078)) ([52c8646](https://github.com/icholy/gritz/commit/52c8646e41abceac614d6b77700c43dd519b5785))

## [2.4.0](https://github.com/icholy/gritz/compare/v2.3.2...v2.4.0) (2026-06-28)


### Features

* share a GitHub App installation across gritz orgs ([#1043](https://github.com/icholy/gritz/issues/1043)) ([304a2ee](https://github.com/icholy/gritz/commit/304a2ee5f7bb68581c9e3fe34ee7fc71f17ff12e))
* **webui:** link existing GitHub installation by ID ([#1073](https://github.com/icholy/gritz/issues/1073)) ([3307010](https://github.com/icholy/gritz/commit/3307010d668d1287df1b5e6c0c6b5889a147eaf5))


### Bug Fixes

* **deps:** update module github.com/bradleyfalzon/ghinstallation/v2 to v2.19.0 ([#1069](https://github.com/icholy/gritz/issues/1069)) ([851e93b](https://github.com/icholy/gritz/commit/851e93b2a748b6b798aee10901d3a0b7bee02823))
* **deps:** update module github.com/jackc/pgx/v5 to v5.10.0 ([#1070](https://github.com/icholy/gritz/issues/1070)) ([3a28657](https://github.com/icholy/gritz/commit/3a28657f25d7dd7b1c7ab160bb9086f26cd0d137))
* **deps:** update module github.com/urfave/cli/v3 to v3.10.0 ([#1071](https://github.com/icholy/gritz/issues/1071)) ([b33bcba](https://github.com/icholy/gritz/commit/b33bcbae833e05f6ec7052f35c7155a9cd728319))
* **deps:** update module github.com/zitadel/zitadel-go/v3 to v3.29.1 ([#1061](https://github.com/icholy/gritz/issues/1061)) ([bd3b1f9](https://github.com/icholy/gritz/commit/bd3b1f9238443ee25c726873e2a745948aa036c2))


### Miscellaneous

* **deps:** update actions/checkout action to v7 ([#1072](https://github.com/icholy/gritz/issues/1072)) ([1c9211f](https://github.com/icholy/gritz/commit/1c9211fc5c7a6562f7093eb7f07614fd88f22a28))
* **deps:** update alpine docker tag to v3.24 ([#1062](https://github.com/icholy/gritz/issues/1062)) ([4e8571c](https://github.com/icholy/gritz/commit/4e8571ce7637e9bbaeb2b55a3d5fa75bd636c120))
* **deps:** update dependency @bufbuild/buf to v1.71.0 ([#1063](https://github.com/icholy/gritz/issues/1063)) ([2e12c5a](https://github.com/icholy/gritz/commit/2e12c5a2faddac7ffbc0df7104b7974d6213ef3c))
* **deps:** update dependency @connectrpc/connect to v2.1.2 ([#1038](https://github.com/icholy/gritz/issues/1038)) ([52109e1](https://github.com/icholy/gritz/commit/52109e16a481d00a26203e46b690d22b858aa69e))
* **deps:** update dependency @connectrpc/connect-web to v2.1.2 ([#1039](https://github.com/icholy/gritz/issues/1039)) ([e7ae8a4](https://github.com/icholy/gritz/commit/e7ae8a4b3157d2aba7d8b6d884929c1525b9bece))
* **deps:** update dependency @types/node to v24.13.2 ([#1064](https://github.com/icholy/gritz/issues/1064)) ([de48071](https://github.com/icholy/gritz/commit/de4807193a680353c06f6d66778a6237b54b2b86))
* **deps:** update dependency eslint to v10.5.0 ([#1065](https://github.com/icholy/gritz/issues/1065)) ([a4cd2c6](https://github.com/icholy/gritz/commit/a4cd2c6028631169b950c9caf2ff4c4f02e7167e))
* **deps:** update dependency eslint-plugin-react-refresh to v0.5.3 ([#1041](https://github.com/icholy/gritz/issues/1041)) ([7911646](https://github.com/icholy/gritz/commit/791164626457c978bf78f708b13087d49c48bec6))
* **deps:** update dependency lucide-react to v1.21.0 ([#1066](https://github.com/icholy/gritz/issues/1066)) ([91f3430](https://github.com/icholy/gritz/commit/91f3430e19f53da3a6c10ad3cbb9bbcd1c9b94dd))
* **deps:** update dependency npm:pnpm to v11.6.0 ([#1035](https://github.com/icholy/gritz/issues/1035)) ([d9bc1e6](https://github.com/icholy/gritz/commit/d9bc1e699f44de74a9f766db88ff883271bd0789))
* **deps:** update dependency npm:pnpm to v11.7.0 ([#1045](https://github.com/icholy/gritz/issues/1045)) ([c5465d1](https://github.com/icholy/gritz/commit/c5465d1fd8eea6cac2f641caeb3a800b73ace5a8))
* **deps:** update dependency npm:pnpm to v11.8.0 ([#1058](https://github.com/icholy/gritz/issues/1058)) ([8d949c6](https://github.com/icholy/gritz/commit/8d949c6f3a3e5a16fc4469578c206e1dd03656af))
* **deps:** update dependency prettier to v3.8.4 ([#1042](https://github.com/icholy/gritz/issues/1042)) ([ab28b1b](https://github.com/icholy/gritz/commit/ab28b1bc44f24c886451c647e6825f5db3d9791a))
* **deps:** update dependency vitest to v4.1.9 ([#1059](https://github.com/icholy/gritz/issues/1059)) ([dae6e68](https://github.com/icholy/gritz/commit/dae6e68b961281aef13531c4b99580ef38fbf5d0))
* **deps:** update happy-dom monorepo ([#1047](https://github.com/icholy/gritz/issues/1047)) ([1101749](https://github.com/icholy/gritz/commit/11017490d05cd723ba9f996b2046ae63b7b253b0))
* **deps:** update happy-dom monorepo ([#1050](https://github.com/icholy/gritz/issues/1050)) ([89abd7f](https://github.com/icholy/gritz/commit/89abd7f8c0771aef6930217b53347745e32b19a4))
* **deps:** update happy-dom monorepo ([#1055](https://github.com/icholy/gritz/issues/1055)) ([6160db1](https://github.com/icholy/gritz/commit/6160db1bdbe8b50cdc42cf72ad8461e4c96b875a))
* **deps:** update happy-dom monorepo to v20.10.3 ([#1044](https://github.com/icholy/gritz/issues/1044)) ([8e4274d](https://github.com/icholy/gritz/commit/8e4274d0f12db42a32b04bc577f7456c252c2416))
* **deps:** update module github.com/bufbuild/buf to v1.71.0 ([#1067](https://github.com/icholy/gritz/issues/1067)) ([c0b158b](https://github.com/icholy/gritz/commit/c0b158b8b246c8ea251ef4fb7a19a79822c4890d))
* **deps:** update module golang.org/x/tools to v0.46.0 ([#1068](https://github.com/icholy/gritz/issues/1068)) ([88bdca4](https://github.com/icholy/gritz/commit/88bdca4f83c68e8901672f5045435822f80f4c6b))
* **deps:** update radix-ui-primitives monorepo ([#1056](https://github.com/icholy/gritz/issues/1056)) ([645b474](https://github.com/icholy/gritz/commit/645b47498ab17cdc8b5cc4bd39718f42bedbf08e))
* **deps:** update react monorepo ([#1057](https://github.com/icholy/gritz/issues/1057)) ([363a741](https://github.com/icholy/gritz/commit/363a741263c9247d3bd6c5bb475436d1708c8a8d))
* **deps:** update tailwindcss monorepo to v4.3.1 ([#1060](https://github.com/icholy/gritz/issues/1060)) ([b26553c](https://github.com/icholy/gritz/commit/b26553ca9b9bf7dba26149f88b085ef6f401937a))
* **deps:** update typescript-eslint monorepo ([#1046](https://github.com/icholy/gritz/issues/1046)) ([344539a](https://github.com/icholy/gritz/commit/344539a0b80eaa9a2449aef9b68bbaac8f249ccb))
* **deps:** update webui to TypeScript 7.0 RC ([#1037](https://github.com/icholy/gritz/issues/1037)) ([b5e7606](https://github.com/icholy/gritz/commit/b5e7606f31e7e9a8bde38d912fd5f2bb4db6404d))

## [2.3.2](https://github.com/icholy/gritz/compare/v2.3.1...v2.3.2) (2026-06-19)


### Bug Fixes

* **webui:** expand agent output by default in timeline ([#1032](https://github.com/icholy/gritz/issues/1032)) ([c956bc3](https://github.com/icholy/gritz/commit/c956bc30df6deedf1d57241c0121857c790122ac))

## [2.3.1](https://github.com/icholy/gritz/compare/v2.3.0...v2.3.1) (2026-06-18)


### Bug Fixes

* **eventrouter:** drop redundant RESTARTED lifecycle event on event wake ([#1024](https://github.com/icholy/gritz/issues/1024)) ([4b1da8a](https://github.com/icholy/gritz/commit/4b1da8a1e9af9907e122cbcf2d522d568ba454a7))


### Miscellaneous

* **deps:** update dependency npm:pnpm to v11.5.3 ([#1018](https://github.com/icholy/gritz/issues/1018)) ([1ab8514](https://github.com/icholy/gritz/commit/1ab8514abfb01baaceae303f8949b00e63c933da))

## [2.3.0](https://github.com/icholy/gritz/compare/v2.2.1...v2.3.0) (2026-06-17)


### Features

* **github:** add routing rule trigger for PR created ([#1021](https://github.com/icholy/gritz/issues/1021)) ([3379d24](https://github.com/icholy/gritz/commit/3379d24ca584082d21635d0da9a6a0a368f67c17))


### Miscellaneous

* **deps:** update dependency @tailwindcss/typography to v0.5.20 ([#1016](https://github.com/icholy/gritz/issues/1016)) ([94adef9](https://github.com/icholy/gritz/commit/94adef9f526209b69b2070f7761530882f74ffde))
* **deps:** update dependency flyctl to v0.4.59 ([#1015](https://github.com/icholy/gritz/issues/1015)) ([b18b84c](https://github.com/icholy/gritz/commit/b18b84c50c90472c72990b5ab731c54b5c04ab4b))
* **deps:** update dependency go to v1.26.4 ([#1017](https://github.com/icholy/gritz/issues/1017)) ([bcc342b](https://github.com/icholy/gritz/commit/bcc342b72b0f4a50310a87f83fa5903a5cfd9418))
* **deps:** update dependency vite to v8.0.16 [security] ([#1013](https://github.com/icholy/gritz/issues/1013)) ([237ed72](https://github.com/icholy/gritz/commit/237ed72a8ca69396d0ff9d338298729dd67c1792))
* **deps:** update typescript-eslint monorepo to v8.61.0 ([#1010](https://github.com/icholy/gritz/issues/1010)) ([ad52f62](https://github.com/icholy/gritz/commit/ad52f625e9fb3997e55f1852fe3c7a90b1b2b295))

## [2.2.1](https://github.com/icholy/gritz/compare/v2.2.0...v2.2.1) (2026-06-15)


### Bug Fixes

* surface routing-rule trigger as leading external event ([#1008](https://github.com/icholy/gritz/issues/1008)) ([d464413](https://github.com/icholy/gritz/commit/d464413d8d0c5bb6421e982373329ee6b82868ca))

## [2.2.0](https://github.com/icholy/gritz/compare/v2.1.0...v2.2.0) (2026-06-15)


### Features

* **webui:** support GitHub Flavored Markdown in rendered prose ([#1001](https://github.com/icholy/gritz/issues/1001)) ([c4e8c75](https://github.com/icholy/gritz/commit/c4e8c75a22f7bd5348b1ad6e9bc8bcdf651bb4ec))


### Miscellaneous

* update schema diagram in README ([#1004](https://github.com/icholy/gritz/issues/1004)) ([d86ac1d](https://github.com/icholy/gritz/commit/d86ac1da9483c444c8c2bd34e9b6751f3585c011))

## [2.1.0](https://github.com/icholy/gritz/compare/v2.0.2...v2.1.0) (2026-06-15)


### Features

* **webui:** streamline task page layout and composer ([5d6f3f7](https://github.com/icholy/gritz/commit/5d6f3f77d8537da1f253e488506439bbe711f87d))

## [2.0.2](https://github.com/icholy/gritz/compare/v2.0.1...v2.0.2) (2026-06-15)


### Bug Fixes

* emit link event before instruction in eventrouter created tasks ([#992](https://github.com/icholy/gritz/issues/992)) ([b47cd4d](https://github.com/icholy/gritz/commit/b47cd4d5202de7037243725bec4d80a4b3356b9d))
* show routing rule as actor on router-created lifecycle events ([#996](https://github.com/icholy/gritz/issues/996)) ([aeca52d](https://github.com/icholy/gritz/commit/aeca52d9a812ac3eaa5440081c1bd868b8573dc5))

## [2.0.1](https://github.com/icholy/gritz/compare/v2.0.0...v2.0.1) (2026-06-15)


### Bug Fixes

* emit Created lifecycle event before instruction events ([#988](https://github.com/icholy/gritz/issues/988)) ([fd89605](https://github.com/icholy/gritz/commit/fd8960538afe698760b42090d961eff0bb319d37))
* include changed fields in updated lifecycle event ([#989](https://github.com/icholy/gritz/issues/989)) ([fde159a](https://github.com/icholy/gritz/commit/fde159a972c4455128a901df6cc1c1d856ca63a1))
* remove separate links section from task UI ([#987](https://github.com/icholy/gritz/issues/987)) ([c469b36](https://github.com/icholy/gritz/commit/c469b36dbb834d9ebceef984fed2538055af63ff))


### Miscellaneous

* **deps:** update dependency flyctl to v0.4.58 ([#982](https://github.com/icholy/gritz/issues/982)) ([c35d099](https://github.com/icholy/gritz/commit/c35d099978a2b917890b1a67a326e0952f8fc448))
* **deps:** update tanstack-router monorepo ([#979](https://github.com/icholy/gritz/issues/979)) ([abc7c45](https://github.com/icholy/gritz/commit/abc7c45b5eb8bb78c55ea8b7cd61d10535b26f1a))
* **deps:** update typescript native preview to v7.0.0-dev.20260607.1 ([#980](https://github.com/icholy/gritz/issues/980)) ([fa790d6](https://github.com/icholy/gritz/commit/fa790d6d0e89c78bd5861a2c373d859e7cc02951))
* remove logs table from schema diagram ([#985](https://github.com/icholy/gritz/issues/985)) ([4f7aaf2](https://github.com/icholy/gritz/commit/4f7aaf2f56b57419abc2700d9795c1789f69e026))

## [2.0.0](https://github.com/icholy/gritz/compare/v1.4.0...v2.0.0) (2026-06-14)


### ⚠ BREAKING CHANGES

* remove orphaned CreateEvent RPC and its UI ([#974](https://github.com/icholy/gritz/issues/974))
* parameterize ListEvents store filter, rename RPC to ListExternalEvents ([#972](https://github.com/icholy/gritz/issues/972))
* lifecycle events replace audit/info/error logs, drop logs table ([#966](https://github.com/icholy/gritz/issues/966))
* instruction events replace tasks.instructions ([#959](https://github.com/icholy/gritz/issues/959))
* the Event proto message and the events table are incompatible with the prior flat shape; existing events are not migrated.
* removes the AddEventTask, RemoveEventTask, and ListEventTasks RPCs and the event_tasks table.
* removes the ListChildTasks RPC, the child_tasks token capability, and the Task.parent / GetTaskDetailsResponse.children fields.

### Features

* **webui:** make the task timeline the single activity view ([#975](https://github.com/icholy/gritz/issues/975)) ([633e29b](https://github.com/icholy/gritz/commit/633e29b55b34bfbe0996ce6b819759a2d5b6c998))


### Bug Fixes

* passthrough any connect error code in task/runner handlers ([#970](https://github.com/icholy/gritz/issues/970)) ([4fa2e47](https://github.com/icholy/gritz/commit/4fa2e4709ffb74d50976acb50bdc8c7b87f0e46c))
* render activity timeline oldest-first ([#976](https://github.com/icholy/gritz/issues/976)) ([4e27370](https://github.com/icholy/gritz/commit/4e27370941a858484d7010ca8cf4e7870479613a))
* **webui:** render each report as its own timeline entry ([#977](https://github.com/icholy/gritz/issues/977)) ([d716bb5](https://github.com/icholy/gritz/commit/d716bb5b8f854ea7bfddd70d637412ebb8248bbc))


### Miscellaneous

* inline NewLifecycleEvent, add TaskStatus.Label ([#967](https://github.com/icholy/gritz/issues/967)) ([92269d2](https://github.com/icholy/gritz/commit/92269d26396195602975234929a0bbb86cfb2961))
* instruction events replace tasks.instructions ([#959](https://github.com/icholy/gritz/issues/959)) ([c1672bf](https://github.com/icholy/gritz/commit/c1672bf233aacef2150d5aaa4da569707de0e0f1))
* lifecycle events replace audit/info/error logs, drop logs table ([#966](https://github.com/icholy/gritz/issues/966)) ([65ff0b6](https://github.com/icholy/gritz/commit/65ff0b67faf2639cd54eec64a5a54c189c2176b1))
* link events as timeline source of truth, task_links the projection ([#961](https://github.com/icholy/gritz/issues/961)) ([819dcc5](https://github.com/icholy/gritz/commit/819dcc5b8ca0132c6af188760f4b7a8af19e0410))
* make events task-scoped ([#956](https://github.com/icholy/gritz/issues/956)) ([52a49b5](https://github.com/icholy/gritz/commit/52a49b530616a55d5764d2e61ffb5049a63e8071))
* make runnerLifecycleEvent a RunnerEvent method ([#969](https://github.com/icholy/gritz/issues/969)) ([d7b01d3](https://github.com/icholy/gritz/commit/d7b01d37b79a786536066b6b13335ad991a652d6))
* parameterize ListEvents store filter, rename RPC to ListExternalEvents ([#972](https://github.com/icholy/gritz/issues/972)) ([fedccce](https://github.com/icholy/gritz/commit/fedccce1a1325af819a0f75abfc9d59f232a0cdc))
* remove child tasks ([#954](https://github.com/icholy/gritz/issues/954)) ([6602667](https://github.com/icholy/gritz/commit/6602667804b22404561f07ba448ba586345d155a))
* remove orphaned CreateEvent RPC and its UI ([#974](https://github.com/icholy/gritz/issues/974)) ([03c913f](https://github.com/icholy/gritz/commit/03c913f47d10bece0d7b339ba1888fa6c0c2e5f1))
* report tool writes a report event ([#964](https://github.com/icholy/gritz/issues/964)) ([c601e89](https://github.com/icholy/gritz/commit/c601e895141480308edab3809583f24247fee6e7))
* type the Event payload as a oneof ([#957](https://github.com/icholy/gritz/issues/957)) ([8f1acb9](https://github.com/icholy/gritz/commit/8f1acb99c39b69dc33bbcb1cb76160efbf6ff657))

## [1.4.0](https://github.com/icholy/gritz/compare/v1.3.0...v1.4.0) (2026-06-10)


### Features

* **runner:** abstract the sandbox runtime behind a backend interface ([#937](https://github.com/icholy/gritz/issues/937)) ([75bb3bf](https://github.com/icholy/gritz/commit/75bb3bf1ed04006be9c7cce151ac8111d87a2ec9))


### Miscellaneous

* **deps:** update typescript-eslint monorepo to v8.60.1 ([#931](https://github.com/icholy/gritz/issues/931)) ([004a064](https://github.com/icholy/gritz/commit/004a064ed07c1c0258c291886d0ddfbfb5712c29))

## [1.3.0](https://github.com/icholy/gritz/compare/v1.2.0...v1.3.0) (2026-06-10)


### Features

* move ownership of task lifecycle events into the driver ([#934](https://github.com/icholy/gritz/issues/934)) ([e87c84f](https://github.com/icholy/gritz/commit/e87c84f7a4d5996dd3fa6739e9ece1ac7dbe25b5))


### Miscellaneous

* add MCP server and GitHub/Jira webhooks to architecture diagram ([08037f9](https://github.com/icholy/gritz/commit/08037f94b17ce351690900014778c592ac37ccbb))
* **deps:** update tanstack-router monorepo ([#929](https://github.com/icholy/gritz/issues/929)) ([989158d](https://github.com/icholy/gritz/commit/989158d5d051299174c565711b3eee2b475f317c))
* **deps:** update typescript native preview to v7.0.0-dev.20260527.2 ([#930](https://github.com/icholy/gritz/issues/930)) ([111e291](https://github.com/icholy/gritz/commit/111e291a8687059c15321a86017803555970df90))
* move eliminate-runner-socket-proxy proposal to implemented ([86ab487](https://github.com/icholy/gritz/commit/86ab487bec28fcb75b89489580083bec3ec91b67))
* update architecture diagram for direct C2 connection ([67e7aa4](https://github.com/icholy/gritz/commit/67e7aa40c3606f0f451d46a6f5af1c45f5458b2a))
* **webui:** add Vitest harness with first test case ([#927](https://github.com/icholy/gritz/issues/927)) ([bedf362](https://github.com/icholy/gritz/commit/bedf36289c1595a9a8a8e69c736e2e064827338b))
* **webui:** test AuthTransport with MSW ([#928](https://github.com/icholy/gritz/issues/928)) ([d9c3978](https://github.com/icholy/gritz/commit/d9c39784189226322836978b9fe4bd762c93151c))

## [1.2.0](https://github.com/icholy/gritz/compare/v1.1.1...v1.2.0) (2026-06-07)


### Features

* **agent:** summarize tool-call inputs in logs ([#896](https://github.com/icholy/gritz/issues/896)) ([6974425](https://github.com/icholy/gritz/commit/6974425ec9fd82d602ad191cb25d6b0100049ffb))
* **auth:** add CreateTaskToken issuance RPC ([#909](https://github.com/icholy/gritz/issues/909)) ([f05c529](https://github.com/icholy/gritz/commit/f05c529aa346fbd5a7cdd436327d79827036a57d))
* **auth:** carry authscope scopes on xat_ API keys ([#905](https://github.com/icholy/gritz/issues/905)) ([746c833](https://github.com/icholy/gritz/commit/746c8339bcf304708ce2beb01a50c1ac37948204))
* **auth:** carry scopes on the authenticated caller ([#900](https://github.com/icholy/gritz/issues/900)) ([9aa16ad](https://github.com/icholy/gritz/commit/9aa16ad9615208107ee3a3700341bbd67cf26ef5))
* **mcp:** expose task archive_after in local create_task ([#904](https://github.com/icholy/gritz/issues/904)) ([ecd9569](https://github.com/icholy/gritz/commit/ecd9569079c6fa2aac3beaa7c9c4773636c0ddbc))
* **scope:** add generic scope-matching engine ([#897](https://github.com/icholy/gritz/issues/897)) ([54810f3](https://github.com/icholy/gritz/commit/54810f3f7331a8e9afa956e53cc6455c4562a468))


### Bug Fixes

* **deps:** update opentelemetry ([#885](https://github.com/icholy/gritz/issues/885)) ([53ffc74](https://github.com/icholy/gritz/commit/53ffc7492febbd7ecab90e0c14be1ca777dbf730))
* emit clean org query params in task deep links ([#901](https://github.com/icholy/gritz/issues/901)) ([94a85e2](https://github.com/icholy/gritz/commit/94a85e2149566fc43fbf41e773a4d904595da770))
* **github:** remove confused face reaction on unwoken events ([#888](https://github.com/icholy/gritz/issues/888)) ([99fdbf1](https://github.com/icholy/gritz/commit/99fdbf1f10b22b0d0deee6c355f76b03fc6f9fde))
* **model:** json-quote org query param in TaskURL deep links ([#898](https://github.com/icholy/gritz/issues/898)) ([42805dc](https://github.com/icholy/gritz/commit/42805dcd040479e3b8b7c55e936a95e5f3d81e1e))
* **webui:** shorten routing rules button label to "Rule" ([#873](https://github.com/icholy/gritz/issues/873)) ([bada7cf](https://github.com/icholy/gritz/commit/bada7cf13f24d0a2781ef76dcd2338d0669c5d11))


### Miscellaneous

* **auth:** convert AgentFilter to the scope engine ([#902](https://github.com/icholy/gritz/issues/902)) ([678f52c](https://github.com/icholy/gritz/commit/678f52ce75b85fcb04449ff2f7caca955ac76ba7))
* **auth:** enforce per-task scopes in apiserver handlers ([#911](https://github.com/icholy/gritz/issues/911)) ([ed1f633](https://github.com/icholy/gritz/commit/ed1f633e240670e7ddf4b75447685f9896ee1244))
* **deps:** update dependency @bufbuild/buf to v1.70.0 ([#877](https://github.com/icholy/gritz/issues/877)) ([82ad5a4](https://github.com/icholy/gritz/commit/82ad5a48424a82997575e8ada93685ffe3cb1aa1))
* **deps:** update dependency date-fns to v4.4.0 ([#889](https://github.com/icholy/gritz/issues/889)) ([d13156e](https://github.com/icholy/gritz/commit/d13156ee3c7db5c78d6c127f3fb2201e8a549dac))
* **deps:** update dependency dbmate to v2.33.0 ([#881](https://github.com/icholy/gritz/issues/881)) ([a96b6a8](https://github.com/icholy/gritz/commit/a96b6a849e47579376ebee4c33630896697b8eca))
* **deps:** update dependency flyctl to v0.4.56 ([#875](https://github.com/icholy/gritz/issues/875)) ([b95da6a](https://github.com/icholy/gritz/commit/b95da6aaacb2653df4e98862a746c808341fc09c))
* **deps:** update dependency flyctl to v0.4.57 ([#876](https://github.com/icholy/gritz/issues/876)) ([c00df3f](https://github.com/icholy/gritz/commit/c00df3f09b81ccc6f8907752cee0ec6509603b94))
* **deps:** update dependency sops to v3.13.1 ([#882](https://github.com/icholy/gritz/issues/882)) ([111d193](https://github.com/icholy/gritz/commit/111d193fa348a9b6e98553f5d2b909db2c46c0a0))
* **deps:** update module github.com/bufbuild/buf to v1.70.0 ([#883](https://github.com/icholy/gritz/issues/883)) ([bb34266](https://github.com/icholy/gritz/commit/bb34266ae9605d72465d8f70cba8a3b86d0794ee))
* **deps:** update node.js to v25.9.0 ([#884](https://github.com/icholy/gritz/issues/884)) ([51e614b](https://github.com/icholy/gritz/commit/51e614bf507f4d1ad73229b37fa18739ed0fb910))
* rename "archive after" to "auto archive" ([#910](https://github.com/icholy/gritz/issues/910)) ([4670a45](https://github.com/icholy/gritz/commit/4670a45f1e71bb4ad9825db4706093307033bae4))
* **runner:** connect agents directly to the C2 ([#912](https://github.com/icholy/gritz/issues/912)) ([698c070](https://github.com/icholy/gritz/commit/698c070182ff1a76091ff3bf1f2ec2699ed8fd10))

## [1.1.1](https://github.com/icholy/gritz/compare/v1.1.0...v1.1.1) (2026-06-02)


### Bug Fixes

* **webui:** hide routing rules Filters and Action columns on small screens ([#870](https://github.com/icholy/gritz/issues/870)) ([43da2c8](https://github.com/icholy/gritz/commit/43da2c84bc2b70ef510cdac770dfaa6635101aa9))

## [1.1.0](https://github.com/icholy/gritz/compare/v1.0.0...v1.1.0) (2026-06-02)


### Features

* **webui:** add Atlassian icon to settings page ([#859](https://github.com/icholy/gritz/issues/859)) ([9e8729a](https://github.com/icholy/gritz/commit/9e8729a84e1bddeac8202a1582cb82096a841d86))
* **webui:** show auto-archive countdown on archive button ([#868](https://github.com/icholy/gritz/issues/868)) ([2018c26](https://github.com/icholy/gritz/commit/2018c26afe66529a78cf0e41bf68178ab04382f5)), closes [#865](https://github.com/icholy/gritz/issues/865)


### Bug Fixes

* don't react 😕 for matched-only events on non-waking rules ([#867](https://github.com/icholy/gritz/issues/867)) ([6f4875a](https://github.com/icholy/gritz/commit/6f4875a71dec7f0c71b171b25bf76e6f3ded802a))
* mount postgres volume at /var/lib/postgresql for pg18 ([#869](https://github.com/icholy/gritz/issues/869)) ([d37b2ba](https://github.com/icholy/gritz/commit/d37b2ba3ae3769a773a663b0daedff7283568c76))
* show both wake and create badges in routing rule action column ([#858](https://github.com/icholy/gritz/issues/858)) ([dcd972e](https://github.com/icholy/gritz/commit/dcd972ef588d9cd2376c69486069ace5166642f1))
* **webui:** rename routing rules Labels column to Filters ([#862](https://github.com/icholy/gritz/issues/862)) ([2a13d08](https://github.com/icholy/gritz/commit/2a13d082a20879d80b2d695196b8d93fbdd194a9))

## [1.0.0](https://github.com/icholy/gritz/compare/v0.24.1...v1.0.0) (2026-06-02)


### ⚠ BREAKING CHANGES

* existing persisted rules deserialize with the bool zero value (false) and stop waking until re-saved. This is intended. The in-code defaultRules fallback sets Wakeup: true explicitly so default routing keeps waking. UI-created rules default the toggle to checked.

### Features

* add link routing_url schema, model, and proto ([#848](https://github.com/icholy/gritz/issues/848)) ([128f7ee](https://github.com/icholy/gritz/commit/128f7eee522d7a97bc8e068719e6b86a84c8458d))
* add RoutingRule Wakeup struct to opt out of waking linked tasks ([#855](https://github.com/icholy/gritz/issues/855)) ([ae22ab5](https://github.com/icholy/gritz/commit/ae22ab5a2109df6cf228b4a063286055977edbb0))
* **atlassian:** emit label_added events from issue_updated webhooks ([#840](https://github.com/icholy/gritz/issues/840)) ([4478c8b](https://github.com/icholy/gritz/commit/4478c8b49ace904aa13687056f69cebf3eeea751))
* **atlassian:** parse label changes from issue_updated webhooks ([#838](https://github.com/icholy/gritz/issues/838)) ([809d4cc](https://github.com/icholy/gritz/commit/809d4cc1bf521a4552127ad4b146c6326c9eb2a2))
* **eventrouter:** add generic Value membership routing match ([#846](https://github.com/icholy/gritz/issues/846)) ([9de90ef](https://github.com/icholy/gritz/commit/9de90ef58f64b54f4934d85ef7cdbe181051ded6))
* github pull_request_closed routing event ([#854](https://github.com/icholy/gritz/issues/854)) ([8d7568f](https://github.com/icholy/gritz/commit/8d7568f62bb9c78ac2eb5787a4b561f440fd4bef))
* **githubserver:** add label_added event routing ([#847](https://github.com/icholy/gritz/issues/847)) ([bf3dd00](https://github.com/icholy/gritz/commit/bf3dd00707baa4e6a9326cbfb6454eca8313457b))
* **model:** add RoutingURL function for event routing ([#839](https://github.com/icholy/gritz/issues/839)) ([23e44bb](https://github.com/icholy/gritz/commit/23e44bb91af64761a6c8d224c2ab1805794f38e9))
* route links by derived routing key ([#850](https://github.com/icholy/gritz/issues/850)) ([d36e02d](https://github.com/icholy/gritz/commit/d36e02dd12169444d01e41528e39c5285971910d))
* webhooks emit expressive trigger URL ([#851](https://github.com/icholy/gritz/issues/851)) ([72a041d](https://github.com/icholy/gritz/commit/72a041d30fab1bf2366ac8516cd54ed2900bde7d))
* **webui:** add atlassian:label_added event type ([#845](https://github.com/icholy/gritz/issues/845)) ([01e80c5](https://github.com/icholy/gritz/commit/01e80c50492898fafad38b08048a8222975430ee))


### Miscellaneous

* **deps:** update dependency flyctl to v0.4.55 ([#841](https://github.com/icholy/gritz/issues/841)) ([5b7a024](https://github.com/icholy/gritz/commit/5b7a024006a62baabcd4e8b2ba92753609a6d764))
* **deps:** update dependency typescript-eslint to v8.60.0 ([#842](https://github.com/icholy/gritz/issues/842)) ([4e360ff](https://github.com/icholy/gritz/commit/4e360ffcc86ff5799ee754971ad9b20ff054a30d))
* drop routing_key from CreateLink RPC ([#852](https://github.com/icholy/gritz/issues/852)) ([c8ce76e](https://github.com/icholy/gritz/commit/c8ce76ef8bbbe6d5e266cfc8e6942e6d8e1f4efd))
* enable the archiver ([5c0cf5b](https://github.com/icholy/gritz/commit/5c0cf5b9dce5b29d5d735cddc9be9b895567f85c))
* **fly:** pin min_machines_running to 1 for in-process pubsub ([76b1ce7](https://github.com/icholy/gritz/commit/76b1ce73136f72d4b07a0023559a5d849d90f027))
* generalize README event wording from comments to events ([03b16cc](https://github.com/icholy/gritz/commit/03b16cc0b006ceedad615da0088071f014a9be04))
* **githubserver:** react via GraphQL for all event types ([#834](https://github.com/icholy/gritz/issues/834)) ([4284be3](https://github.com/icholy/gritz/commit/4284be3f7574a07aca7685fdbd78c71269c21f86))
* **githubserver:** remove redundant comments in react ([#837](https://github.com/icholy/gritz/issues/837)) ([0ce157f](https://github.com/icholy/gritz/commit/0ce157f242aac277cf81776a1c1168bdad152d4a))
* move atlassian label routing proposal to implemented ([81e2d8d](https://github.com/icholy/gritz/commit/81e2d8d6de557df6f4d088ec45fb9ef1461321fb))
* move link routing url proposal to implemented ([ee31e6d](https://github.com/icholy/gritz/commit/ee31e6d11abd6822f38f347e38ee8207c9466e7b))
* rename RoutingURL to RoutingKey ([#849](https://github.com/icholy/gritz/issues/849)) ([9d0ef1c](https://github.com/icholy/gritz/commit/9d0ef1ca51efa3db581640377353d117d6c8a811))
* stub server CreateGitHubToken as unimplemented ([#853](https://github.com/icholy/gritz/issues/853)) ([6c2e6e8](https://github.com/icholy/gritz/commit/6c2e6e8f9f2dbd42ea1b45a00885d69ac9e758bc))

## [0.24.1](https://github.com/icholy/gritz/compare/v0.24.0...v0.24.1) (2026-06-01)


### Bug Fixes

* **githubserver:** react to PR review summaries via GraphQL ([#832](https://github.com/icholy/gritz/issues/832)) ([d918951](https://github.com/icholy/gritz/commit/d918951ac9c1c29c58104c78f7db4bd8aaa70c5c))
* **webui:** restore routing rules table with separate labels column ([#830](https://github.com/icholy/gritz/issues/830)) ([e14edeb](https://github.com/icholy/gritz/commit/e14edeba3602f795f3d6d224d21afd8531a04f24))

## [0.24.0](https://github.com/icholy/gritz/compare/v0.23.1...v0.24.0) (2026-05-31)


### Features

* **githubserver:** react to issue and PR assignment events ([#816](https://github.com/icholy/gritz/issues/816)) ([fb7ad79](https://github.com/icholy/gritz/commit/fb7ad79d2e94fa62f0ff315cf72b54d22abab160)), closes [#811](https://github.com/icholy/gritz/issues/811)


### Bug Fixes

* **eventrouter:** custom routing-rule prompt replaces default preamble ([#823](https://github.com/icholy/gritz/issues/823)) ([6b15a2d](https://github.com/icholy/gritz/commit/6b15a2d89225cd3b86a52d99391dda70a193a0f1))
* install postgresql-client-18 to match the v18 server ([#819](https://github.com/icholy/gritz/issues/819)) ([442cc51](https://github.com/icholy/gritz/commit/442cc51e81ef9e090ffd4972bfdb7acc50a432aa))
* use single-line inline table for dbmate task env ([#812](https://github.com/icholy/gritz/issues/812)) ([7b3a31a](https://github.com/icholy/gritz/commit/7b3a31ab29ec3f8af6fdded7f3c59f18c5abade5))
* **webui:** make routing rules list compact on small screens ([#820](https://github.com/icholy/gritz/issues/820)) ([addb199](https://github.com/icholy/gritz/commit/addb19936c09abdebc7fac4cefe84cf948b47460))


### Miscellaneous

* **deps:** update dependency flyctl to v0.4.54 ([#814](https://github.com/icholy/gritz/issues/814)) ([5797645](https://github.com/icholy/gritz/commit/5797645b923c65e5820692cc7d8c12b47832fca8))
* **githubx:** return *http.Client from AppTokenCache ([#828](https://github.com/icholy/gritz/issues/828)) ([973d321](https://github.com/icholy/gritz/commit/973d32105b48b2f7112c06c54f309bab4474a715))
* move mcpswap package under internal/x/ ([#815](https://github.com/icholy/gritz/issues/815)) ([b87af55](https://github.com/icholy/gritz/commit/b87af55d1acd303b670ce35f18f211139a95bc25))

## [0.23.1](https://github.com/icholy/gritz/compare/v0.23.0...v0.23.1) (2026-05-31)


### Bug Fixes

* **githubx:** build installation transports from pre-parsed private key ([#804](https://github.com/icholy/gritz/issues/804)) ([16b79fe](https://github.com/icholy/gritz/commit/16b79fe4914257e52e73863f0a35d927bec44536))


### Miscellaneous

* move github comment reactions proposal to implemented ([2cb722d](https://github.com/icholy/gritz/commit/2cb722d23cb1334c1b433412229b644d4150538a))

## [0.23.0](https://github.com/icholy/gritz/compare/v0.22.2...v0.23.0) (2026-05-31)


### Features

* add archive-after option to routing-rule create-task config ([#786](https://github.com/icholy/gritz/issues/786)) ([cfb0e89](https://github.com/icholy/gritz/commit/cfb0e8915655fc0e0132ab13bc950a4b4ce21a65))
* add OnRouteOutcome callback to eventrouter ([#791](https://github.com/icholy/gritz/issues/791)) ([519d7d7](https://github.com/icholy/gritz/commit/519d7d7030fef073409b57431fddfa1e7094695f))
* add reaction-target coordinates to GitHubMeta ([#792](https://github.com/icholy/gritz/issues/792)) ([964f419](https://github.com/icholy/gritz/commit/964f4193171a71d1443b90298c638fe7cdf8975d))
* add reusable githubx.AppTokenCache ([#785](https://github.com/icholy/gritz/issues/785)) ([7573021](https://github.com/icholy/gritz/commit/757302149ddb1ddb4acc9e94a6b9e54d4dddd305))
* explicit per-task channel subscriptions in mcp bridge ([#798](https://github.com/icholy/gritz/issues/798)) ([f4130aa](https://github.com/icholy/gritz/commit/f4130aa3945fc1ce6e1b4b142d69d6b173e27ffc))
* react to matched GitHub comments with 👀 ([#796](https://github.com/icholy/gritz/issues/796)) ([0346ae5](https://github.com/icholy/gritz/commit/0346ae5ec3759e7468a24ed047b14f32eecae0a6))


### Bug Fixes

* **deps:** update dependency lucide-react to v1 ([#790](https://github.com/icholy/gritz/issues/790)) ([9e33461](https://github.com/icholy/gritz/commit/9e33461f841965663545aadfbce2a0e5d61dc572))
* **deps:** update module github.com/golang-jwt/jwt/v4 to v5 ([#794](https://github.com/icholy/gritz/issues/794)) ([bd6f4b9](https://github.com/icholy/gritz/commit/bd6f4b95745cd3f1b8f3df881c821ccf2251cb84))
* **deps:** update module github.com/golang-jwt/jwt/v4 to v5 ([#797](https://github.com/icholy/gritz/issues/797)) ([4c15568](https://github.com/icholy/gritz/commit/4c1556871ffb433e8fc0fa551e06d70df2c74001))
* **deps:** update module github.com/golang-jwt/jwt/v4 to v5 ([#799](https://github.com/icholy/gritz/issues/799)) ([dfaca44](https://github.com/icholy/gritz/commit/dfaca445a055636c92abcc3386c4f4c383e73e44))
* **deps:** update module github.com/google/go-github/v68 to v88 ([#800](https://github.com/icholy/gritz/issues/800)) ([f9f891e](https://github.com/icholy/gritz/commit/f9f891ee31dce177750e14c25b3f7d93150f6c65))
* ignore non-create/edit GitHub comment webhook actions ([#774](https://github.com/icholy/gritz/issues/774)) ([567588b](https://github.com/icholy/gritz/commit/567588ba3769d42beda90803a79dff1a75c6d9d5))


### Reverts

* back out per-task channel subscription watch tools and skill docs ([856f721](https://github.com/icholy/gritz/commit/856f721a94108deb94f643011cb4a17a11b99a6c))


### Miscellaneous

* build per-installation transports from raw materials in AppTokenCache ([#801](https://github.com/icholy/gritz/issues/801)) ([7e88a8d](https://github.com/icholy/gritz/commit/7e88a8d0539473412ed5119e1aa79690271e9a49)), closes [#787](https://github.com/icholy/gritz/issues/787)
* build release images for linux/amd64 only ([3096dca](https://github.com/icholy/gritz/commit/3096dca61d2b74ba49b0fcdcfc6dcda08b69fec7))
* **deps:** update eslint monorepo to v10 ([#772](https://github.com/icholy/gritz/issues/772)) ([8c874bc](https://github.com/icholy/gritz/commit/8c874bcd3a920886f9a5619eb2f392b2023b5e09))
* **deps:** update googleapis/release-please-action action to v5 ([#778](https://github.com/icholy/gritz/issues/778)) ([b8007c0](https://github.com/icholy/gritz/commit/b8007c07bd85e401f09311ef4e5c9c5e534e816e))
* **deps:** update pnpm/action-setup action to v6 ([#779](https://github.com/icholy/gritz/issues/779)) ([d1ed0e6](https://github.com/icholy/gritz/commit/d1ed0e693ccc82125f314e66820c330bda8dfdf7))
* **deps:** update postgres docker tag to v18 ([#783](https://github.com/icholy/gritz/issues/783)) ([cf81cf1](https://github.com/icholy/gritz/commit/cf81cf14e819c94302956665b1eee41d6238cf2d))
* **deps:** update softprops/action-gh-release action to v3 ([#784](https://github.com/icholy/gritz/issues/784)) ([2a9cd03](https://github.com/icholy/gritz/commit/2a9cd03e473f8e9715bbbbaa5d47cd293fc0c43a))
* dissolve webhookserver into source packages ([#780](https://github.com/icholy/gritz/issues/780)) ([9d308a4](https://github.com/icholy/gritz/commit/9d308a4279e2cade8abe910e605cf702c26c56b5))
* flatten webhook Meta structs (drop GithubUser/AtlassianUser) ([#777](https://github.com/icholy/gritz/issues/777)) ([161c452](https://github.com/icholy/gritz/commit/161c45273a6ed6f0da5601d176df0b60398fb03e))
* move implemented proposals out of draft ([748b729](https://github.com/icholy/gritz/commit/748b7297d4e686952ddeb978de90c4820113710d))
* parse Atlassian webhooks into InputEvent, rename extractors ([#776](https://github.com/icholy/gritz/issues/776)) ([966dad1](https://github.com/icholy/gritz/commit/966dad1090df3279f85a543244e6fd13df8f2956))
* parse GitHub webhooks directly into InputEvent ([#775](https://github.com/icholy/gritz/issues/775)) ([7216541](https://github.com/icholy/gritz/commit/7216541185f14eb55e6571927938df0ed70bbbab))
* promote Atlassian event-type string to a named constant ([#789](https://github.com/icholy/gritz/issues/789)) ([5e39020](https://github.com/icholy/gritz/commit/5e3902071c2329b5e332d6b6cd8a2ae247ecc8e8))
* promote github webhook event-type strings to named constants ([#788](https://github.com/icholy/gritz/issues/788)) ([753727a](https://github.com/icholy/gritz/commit/753727a31dc800c96bef3c04d9b5eea91f247cb5))
* **renovate:** rewrite Go import paths on major module updates ([f81879e](https://github.com/icholy/gritz/commit/f81879e3aea38db4b0d6a804e83b4b061809643a))
* **skills:** document mute-by-default channel notifications and watch tools ([b8686c8](https://github.com/icholy/gritz/commit/b8686c88e58ef7eaa7315239d220d9da559ac1b5))

## [0.22.2](https://github.com/icholy/gritz/compare/v0.22.1...v0.22.2) (2026-05-31)


### Bug Fixes

* copy pnpm-workspace.yaml before webui install in server image ([155117b](https://github.com/icholy/gritz/commit/155117b7ba7b50d7921260cdda1a349a7c081878))


### Miscellaneous

* **deps:** update docker/setup-buildx-action action to v4 ([#764](https://github.com/icholy/gritz/issues/764)) ([acc1d80](https://github.com/icholy/gritz/commit/acc1d8016bef00b37f201ba5db1c568792c2ed77))
* **deps:** update docker/setup-qemu-action action to v4 ([#767](https://github.com/icholy/gritz/issues/767)) ([e9de22f](https://github.com/icholy/gritz/commit/e9de22f001d7bc31ff0c22f749ddef0cd52f03bb))

## [0.22.1](https://github.com/icholy/gritz/compare/v0.22.0...v0.22.1) (2026-05-31)


### Bug Fixes

* install postgresql-client-17 from Debian trixie main ([0437292](https://github.com/icholy/gritz/commit/043729212aaf2600762223288275d86b34ebab60))

## [0.22.0](https://github.com/icholy/gritz/compare/v0.21.0...v0.22.0) (2026-05-31)


### Features

* add assignment-triggered routing rules for GitHub ([#761](https://github.com/icholy/gritz/issues/761)) ([4478868](https://github.com/icholy/gritz/commit/4478868642ce0c55acf50763580b783031a189a0))
* add URL-prefix matching to routing rules ([#763](https://github.com/icholy/gritz/issues/763)) ([cf68f57](https://github.com/icholy/gritz/commit/cf68f57ebe3687dd390263e3dc420ddc5330776d)), closes [#742](https://github.com/icholy/gritz/issues/742)
* **mcp:** add archive_task tool to user-facing MCP server ([#744](https://github.com/icholy/gritz/issues/744)) ([e8c333f](https://github.com/icholy/gritz/commit/e8c333f2e441d739d981ba68701cbe6127d2658c))
* **server:** notify agent channel when task is archived ([#747](https://github.com/icholy/gritz/issues/747)) ([3e663f0](https://github.com/icholy/gritz/commit/3e663f04f8a36d5a45989eebfb5e7eba9eafc05c))
* support routing rules that create tasks ([#746](https://github.com/icholy/gritz/issues/746)) ([8098eb7](https://github.com/icholy/gritz/commit/8098eb7707643232c8e9b658d065a5791bcdbf35))
* **webui:** allow reordering routing rules ([#754](https://github.com/icholy/gritz/issues/754)) ([b27297b](https://github.com/icholy/gritz/commit/b27297b9f72e34460b359b5b7be99ae64db799ef)), closes [#717](https://github.com/icholy/gritz/issues/717)
* **webui:** wire CreateTaskAction into routing-rule editor ([#749](https://github.com/icholy/gritz/issues/749)) ([b0cd154](https://github.com/icholy/gritz/commit/b0cd154bb4424a968c30e4f1a6401630322465e7)), closes [#717](https://github.com/icholy/gritz/issues/717)


### Bug Fixes

* **deps:** update module github.com/xsam/otelsql to v0.42.0 ([#726](https://github.com/icholy/gritz/issues/726)) ([33c0645](https://github.com/icholy/gritz/commit/33c064592e5433b6920b395430cffc6ae109bdfa))
* **deps:** update module github.com/zitadel/oidc/v3 to v3.47.5 ([#728](https://github.com/icholy/gritz/issues/728)) ([c528474](https://github.com/icholy/gritz/commit/c52847455b0ab23e8edf2b28fb17744e8ff4fb14))
* **eventrouter:** suppress wake notifications when no transition ([#748](https://github.com/icholy/gritz/issues/748)) ([caabd69](https://github.com/icholy/gritz/commit/caabd69414d8af8c9430ce96ca259716958707db))
* **mcp:** marshal channel meta as empty object when nil ([5ad5eb7](https://github.com/icholy/gritz/commit/5ad5eb702a03cdf5b8d92b66016fe55bffea7c6d))
* resume setup from failed command ([#762](https://github.com/icholy/gritz/issues/762)) ([5cc04b9](https://github.com/icholy/gritz/commit/5cc04b903981feb8ce3603a27c9f3593fcef41ee))
* **server:** there's always a url ([61577cb](https://github.com/icholy/gritz/commit/61577cbb4e06bd5bf6baaa82da17e4aa6cd0043f))
* switch mise pnpm backend to npm and bump Dockerfile to v11 ([#755](https://github.com/icholy/gritz/issues/755)) ([f290563](https://github.com/icholy/gritz/commit/f29056304add99054863b0d244acae8efc1ccd0f))
* **webui:** fold routing-rules hint into card description ([#759](https://github.com/icholy/gritz/issues/759)) ([23c69bb](https://github.com/icholy/gritz/commit/23c69bbe8cc8562c981ed9417cf9f88883cb5bc1))


### Miscellaneous

* add notification-handling guidance to orchestrator skill ([c3fcde6](https://github.com/icholy/gritz/commit/c3fcde6d1af3bf23ccedddca1cc606f4c6eabaab))
* add Task.IsTerminal() helper ([#756](https://github.com/icholy/gritz/issues/756)) ([40cbb12](https://github.com/icholy/gritz/commit/40cbb12f4d1545697223a566391ebc37de3a307a))
* **deps:** update debian docker tag to v13 ([#731](https://github.com/icholy/gritz/issues/731)) ([709af15](https://github.com/icholy/gritz/commit/709af156c8bbef6aaa9d0065cd0c6d57b7a8aac6))
* **deps:** update dependency @vitejs/plugin-react to v6 ([#732](https://github.com/icholy/gritz/issues/732)) ([bb7865b](https://github.com/icholy/gritz/commit/bb7865b11080a82b1a7c2728705a7c93e1eeccee))
* **deps:** update dependency globals to v17 ([#734](https://github.com/icholy/gritz/issues/734)) ([1eeb5a6](https://github.com/icholy/gritz/commit/1eeb5a6fed2f9aceb22ad035d7eb9a2b0d502d64))
* **deps:** update dependency node to v24 ([#735](https://github.com/icholy/gritz/issues/735)) ([1872a96](https://github.com/icholy/gritz/commit/1872a963ae103c3b70218ec37a533e0fd595d004))
* **deps:** update dependency pnpm to v11 ([#740](https://github.com/icholy/gritz/issues/740)) ([c3a0e77](https://github.com/icholy/gritz/commit/c3a0e7752517934e20704fa9bb741ff820f7d539))
* **deps:** update dependency typescript to v6 ([#750](https://github.com/icholy/gritz/issues/750)) ([c4e59c7](https://github.com/icholy/gritz/commit/c4e59c7647646ac7adbbea41aa9ede10dae2c97c))
* **deps:** update docker/build-push-action action to v7 ([#752](https://github.com/icholy/gritz/issues/752)) ([73df7ee](https://github.com/icholy/gritz/commit/73df7ee6165fa2204dd5d6d3dce86c02618eab40))
* **deps:** update docker/login-action action to v4 ([#757](https://github.com/icholy/gritz/issues/757)) ([96d3a8a](https://github.com/icholy/gritz/commit/96d3a8ab1204a56a418ec3a9a6de55582f08e147))
* **deps:** update docker/metadata-action action to v6 ([#758](https://github.com/icholy/gritz/issues/758)) ([66234ff](https://github.com/icholy/gritz/commit/66234ffda4c95fb50c22470bc9c868f52cb918cd))
* gate notification publishing on Notification.Ignore ([#753](https://github.com/icholy/gritz/issues/753)) ([64af1ee](https://github.com/icholy/gritz/commit/64af1ee5b22288f90a8c775573a5978a4b1398ef))
* move implemented proposals out of draft ([4d78311](https://github.com/icholy/gritz/commit/4d78311c104655de55543ecfe4075c1ca2b32fe2))
* **webui:** make routing-rule form source-aware ([#737](https://github.com/icholy/gritz/issues/737)) ([d92122d](https://github.com/icholy/gritz/commit/d92122d508f4f3c505c48a914cdbd9865b859035))
* **webui:** move routing rule editor to dedicated routes ([#730](https://github.com/icholy/gritz/issues/730)) ([8c48b68](https://github.com/icholy/gritz/commit/8c48b683746e338f6a706935f621e2f93b0e52e7))
* **webui:** promote Events to top-level nav page ([#733](https://github.com/icholy/gritz/issues/733)) ([6d831c9](https://github.com/icholy/gritz/commit/6d831c9852598b13f8f7a2116e050a5d51423dd2))

## [0.21.0](https://github.com/icholy/gritz/compare/v0.20.0...v0.21.0) (2026-05-30)


### Features

* **mcp:** channel-message-gated notifications ([#725](https://github.com/icholy/gritz/issues/725)) ([88720f0](https://github.com/icholy/gritz/commit/88720f0860448433c3d5e309f8f0b18b2f5dccce))


### Bug Fixes

* **deps:** update module connectrpc.com/connect to v1.20.0 ([#723](https://github.com/icholy/gritz/issues/723)) ([ceccde5](https://github.com/icholy/gritz/commit/ceccde558a84d583fc680d6a30d30153043a8d10))
* **deps:** update module github.com/modelcontextprotocol/go-sdk to v1.6.1 ([#724](https://github.com/icholy/gritz/issues/724)) ([9648682](https://github.com/icholy/gritz/commit/9648682ef47b6c1dbace485c9bc6d52b524c6e65))
* **mcp:** suppress self-notifications in the bridge ([#719](https://github.com/icholy/gritz/issues/719)) ([ed23ade](https://github.com/icholy/gritz/commit/ed23aded75537056256537bb1addc9f3dfed9880))


### Miscellaneous

* **deps:** update tanstack-query monorepo to v5.100.14 ([#715](https://github.com/icholy/gritz/issues/715)) ([1a45dd8](https://github.com/icholy/gritz/commit/1a45dd84e0b3ef02c0a44bb3fda8d8f05bc3ba5d))
* keep orchestrator task instructions lean ([6b320a5](https://github.com/icholy/gritz/commit/6b320a58ccf43cb84c4cbf12d9f3955d0c269967))
* throttle tanstack renovate updates to monthly ([#721](https://github.com/icholy/gritz/issues/721)) ([e372f49](https://github.com/icholy/gritz/commit/e372f49d721e87106dba4f0d6215d054e60a58b4))

## [0.20.0](https://github.com/icholy/gritz/compare/v0.19.1...v0.20.0) (2026-05-30)


### Features

* add gritz mcp local stdio command ([#708](https://github.com/icholy/gritz/issues/708)) ([5e34cc0](https://github.com/icholy/gritz/commit/5e34cc0261dab439dd9209bfe81abb89e87e785b))
* **mcp:** push task changes as Claude Code channel events ([#713](https://github.com/icholy/gritz/issues/713)) ([2b74513](https://github.com/icholy/gritz/commit/2b7451306d12d3ed777ff66e7e982d93f38bd58c))
* **webui:** move events into a settings tab ([#710](https://github.com/icholy/gritz/issues/710)) ([346835f](https://github.com/icholy/gritz/commit/346835f1ddcee8c3965c7579d19df60131f5d740))


### Bug Fixes

* **runner:** wake main loop when a concurrency slot frees ([#711](https://github.com/icholy/gritz/issues/711)) ([b3c9be3](https://github.com/icholy/gritz/commit/b3c9be374b57e670c9ce4d6b757359c215cb0e8b))
* **webui:** remove Recent Events card description ([b701b62](https://github.com/icholy/gritz/commit/b701b622154f6ece7707d9d265ec064473df72f6))


### Miscellaneous

* add gritz-orchestrator skill ([ec4c2ac](https://github.com/icholy/gritz/commit/ec4c2acd988112a12848c7f91df78eec17af013d))
* extract shared SSE notification subscriber into gritzclient ([#714](https://github.com/icholy/gritz/issues/714)) ([361109a](https://github.com/icholy/gritz/commit/361109a28c2dbcdfec9bae149b5c2dd58d9f34ca))
* extract wakeup.Chan coalescing wake-up signal ([#712](https://github.com/icholy/gritz/issues/712)) ([b11174d](https://github.com/icholy/gritz/commit/b11174d48dc639a1694fe972303f5a05f9306920))
* move agent mcp server under tool subcommand ([#705](https://github.com/icholy/gritz/issues/705)) ([12a4fdb](https://github.com/icholy/gritz/commit/12a4fdb09c62d3881ff08f078e67d2a2356d4672))
* organize the proposals ([e90ef2f](https://github.com/icholy/gritz/commit/e90ef2f81d69edc4982dd397bc1e327b7c6fee03))
* remove redundant TestRunnerWakeChannel ([a7a8cc8](https://github.com/icholy/gritz/commit/a7a8cc892cfd8c78641e1b8b544fc16544747497))
* rework channels proposal around local mcp bridge ([#706](https://github.com/icholy/gritz/issues/706)) ([bed15d1](https://github.com/icholy/gritz/commit/bed15d1f1ef2b5577c8bccb314337f8332d02052))

## [0.19.1](https://github.com/icholy/gritz/compare/v0.19.0...v0.19.1) (2026-05-30)


### Miscellaneous

* **deps:** update dependency @types/react to v19.2.15 ([#699](https://github.com/icholy/gritz/issues/699)) ([5f79162](https://github.com/icholy/gritz/commit/5f79162ecf6cfa9a1272c80b05e6de31f85618b0))
* **deps:** update dependency date-fns to v4.2.1 ([#700](https://github.com/icholy/gritz/issues/700)) ([d3ce37a](https://github.com/icholy/gritz/commit/d3ce37a847e40678a63d34d6214744bca37ea690))
* **deps:** update dependency date-fns to v4.3.0 ([#702](https://github.com/icholy/gritz/issues/702)) ([d858aba](https://github.com/icholy/gritz/commit/d858ababbb5c2dcb87e3b2d454d2e254da2580b1))
* **deps:** update dependency typescript-eslint to v8.59.4 ([#695](https://github.com/icholy/gritz/issues/695)) ([d857057](https://github.com/icholy/gritz/commit/d8570577de79d141c3bb86381aa867063b18d104))
* **deps:** update tanstack-query monorepo to v5.100.11 ([#696](https://github.com/icholy/gritz/issues/696)) ([1b0943a](https://github.com/icholy/gritz/commit/1b0943a47f3757ac508b4467f13196b5867bdb3c))
* **deps:** update tanstack-query monorepo to v5.100.13 ([#701](https://github.com/icholy/gritz/issues/701)) ([81fd1ac](https://github.com/icholy/gritz/commit/81fd1ac0ea0c34f1f93933ec16baac25496ed2f3))
* **deps:** update tanstack-router monorepo ([#689](https://github.com/icholy/gritz/issues/689)) ([994c5ea](https://github.com/icholy/gritz/commit/994c5ea6f6f59536f90dee0af248e9cb7f35cdfe))
* **deps:** update tanstack-router monorepo ([#697](https://github.com/icholy/gritz/issues/697)) ([47c9fd8](https://github.com/icholy/gritz/commit/47c9fd8e6ba603ff6b621f2305b2869c899a9bd2))
* **deps:** update tanstack-router monorepo ([#698](https://github.com/icholy/gritz/issues/698)) ([bc36594](https://github.com/icholy/gritz/commit/bc36594c3f93e303f0f6757b78d5c8cf9ac9992f))

## [0.19.0](https://github.com/icholy/gritz/compare/v0.18.0...v0.19.0) (2026-05-24)


### Features

* **runner:** wake on SSE task notifications ([#680](https://github.com/icholy/gritz/issues/680)) ([ec664dd](https://github.com/icholy/gritz/commit/ec664ddc2699994a6b1aaf7a67c5a6c06667dc02))
* **server:** route actionable task notifications to runners ([#677](https://github.com/icholy/gritz/issues/677)) ([31bcecf](https://github.com/icholy/gritz/commit/31bcecf257f4036c6697976c254bdbdbfc8b6d19))


### Bug Fixes

* **runner:** bind-mount socket parent dir so it survives runner restart ([#686](https://github.com/icholy/gritz/issues/686)) ([e00b186](https://github.com/icholy/gritz/commit/e00b18697ec886d76106ea395eaa8f8a189946b1))
* **store:** write timestamps in UTC ([#679](https://github.com/icholy/gritz/issues/679)) ([5db29d5](https://github.com/icholy/gritz/commit/5db29d59eda509f7dea562580c31e6e8d5e61b93))


### Miscellaneous

* move runner-sse-events proposal to accepted ([e5a2f7c](https://github.com/icholy/gritz/commit/e5a2f7c852dec139b29eb69f9dddabc0c8de406a))
* **notifyserver:** exercise bearer and cookie auth paths for /events ([186880f](https://github.com/icholy/gritz/commit/186880f4ca6c7303e9b15b84d676d0d202d375b7))
* **server:** move store-backed auth adapters into server package ([#685](https://github.com/icholy/gritz/issues/685)) ([6466efc](https://github.com/icholy/gritz/commit/6466efcaa45cd35a8cf12fbac74c17ff02e16a5f)), closes [#683](https://github.com/icholy/gritz/issues/683)

## [0.18.0](https://github.com/icholy/gritz/compare/v0.17.0...v0.18.0) (2026-05-23)


### Features

* allow accessing different org in different tabs ([#658](https://github.com/icholy/gritz/issues/658)) ([e1ef73d](https://github.com/icholy/gritz/commit/e1ef73d513e59dd25009ee991d26f933f1e7af55))
* auto-archive tasks after configurable timeout ([#655](https://github.com/icholy/gritz/issues/655)) ([93fc393](https://github.com/icholy/gritz/commit/93fc3934da035953e5717ed72c201a16e5931355))
* **runner:** auto-repair stale container network attachments ([#666](https://github.com/icholy/gritz/issues/666)) ([6a894c4](https://github.com/icholy/gritz/commit/6a894c466c0bc83b42fccf9af2d4cc50fd10d79b))
* **runner:** gate child task operations behind workspace scopes ([#672](https://github.com/icholy/gritz/issues/672)) ([204b5dc](https://github.com/icholy/gritz/commit/204b5dc071f10a921e80def79f718916923ae37c))
* **runner:** gate github token issuance behind workspace scopes ([#669](https://github.com/icholy/gritz/issues/669)) ([38521f1](https://github.com/icholy/gritz/commit/38521f1f0a76ea9840a192368bf085d7a861ec54))


### Bug Fixes

* **agent:** only mention child task tools when scope is granted ([#674](https://github.com/icholy/gritz/issues/674)) ([9b1e086](https://github.com/icholy/gritz/commit/9b1e086c20b2252bbe4091d615f2502b02c8cef8))
* explicitly pass org query parameter in all links ([4169031](https://github.com/icholy/gritz/commit/41690317537c2051e8839f85cb39cc965c441b49))
* guard nil github server in CreateGitHubToken ([#667](https://github.com/icholy/gritz/issues/667)) ([a7183ec](https://github.com/icholy/gritz/commit/a7183ec0b3f2c1e5f78fda0e5812d8fdd2803b0c))
* normalize escaped newlines in GitHub App private key ([#665](https://github.com/icholy/gritz/issues/665)) ([163015d](https://github.com/icholy/gritz/commit/163015def2a6dd932c54d01991f610ce9c9aea10))
* parse github private key in githubserver.New ([#663](https://github.com/icholy/gritz/issues/663)) ([64ff92d](https://github.com/icholy/gritz/commit/64ff92d13f020486e158aad9357092389b231eab)), closes [#660](https://github.com/icholy/gritz/issues/660)
* pass org query param in navigate/redirect calls ([#664](https://github.com/icholy/gritz/issues/664)) ([f9a645b](https://github.com/icholy/gritz/commit/f9a645b788940f759e75b1ce43e7b320c7c0db36))
* replace dotenv output format with jq expression to fix newline issue ([0ab9366](https://github.com/icholy/gritz/commit/0ab936688a43632efc6b75eb2b23ba9164a6d589))


### Miscellaneous

* add playwrite mcp dir to .gitignore ([247ac84](https://github.com/icholy/gritz/commit/247ac842b173e4c7d8f70ba765568340353778bd))
* **apiauth:** inline validateAppToken into authenticate ([#676](https://github.com/icholy/gritz/issues/676)) ([62d1b7f](https://github.com/icholy/gritz/commit/62d1b7f03420cbede1983e63557ca51469015050))
* **deps:** update dependency @tanstack/router-vite-plugin to v1.167.5 ([#671](https://github.com/icholy/gritz/issues/671)) ([ff93dc8](https://github.com/icholy/gritz/commit/ff93dc8f825d45f9f7ad04655cfea00a4aa96d78))
* **deps:** update tanstack-router monorepo ([#659](https://github.com/icholy/gritz/issues/659)) ([95324ca](https://github.com/icholy/gritz/commit/95324caadced5c382e817b691997c4b2e75d535b))
* drop X-Auth-Type header dispatch ([#673](https://github.com/icholy/gritz/issues/673)) ([a5ba15e](https://github.com/icholy/gritz/commit/a5ba15ef55aa4aaae4f006e10f235f27b4ad654d))
* move implemented proposals to accepted ([6efb5ab](https://github.com/icholy/gritz/commit/6efb5ab422a5f640ed9d2859f62e24f2292e7524))
* move simplify-bearer-auth-dispatch proposal to accepted ([#675](https://github.com/icholy/gritz/issues/675)) ([0260c86](https://github.com/icholy/gritz/commit/0260c862775218fa935becd503f1fd98d517b595))
* remove debug log ([1b2c72a](https://github.com/icholy/gritz/commit/1b2c72aa67306fabdf997991170016f9a0e184c4))
* remove debug log ([cd8aabf](https://github.com/icholy/gritz/commit/cd8aabf60378417e27c24d14b0f3cce5b386b210))
* remove gritz setup command and device flow ([#668](https://github.com/icholy/gritz/issues/668)) ([ec53ce2](https://github.com/icholy/gritz/commit/ec53ce2008ee06f8e85a28bf47eaeb706fc62e1c))
* remove zitadel bearer middleware from apiauth ([#670](https://github.com/icholy/gritz/issues/670)) ([d4e6bea](https://github.com/icholy/gritz/commit/d4e6beae63feaa9e44f82d3adf2e21d551efdd75))
* run formatter ([6efc665](https://github.com/icholy/gritz/commit/6efc6652cf62eb7f92712ae3393029b92af1cf3b))

## [0.17.0](https://github.com/icholy/gritz/compare/v0.16.0...v0.17.0) (2026-05-23)


### Features

* add get_github_token agent MCP tool ([#651](https://github.com/icholy/gritz/issues/651)) ([7f73c36](https://github.com/icholy/gritz/commit/7f73c365f72e8ba5c37c5da09d6bb904bfd658b7))
* add gritz tool github-mcp subcommand ([#653](https://github.com/icholy/gritz/issues/653)) ([06a9d3a](https://github.com/icholy/gritz/commit/06a9d3a658af85b883f5ccd5aba94ab36fb35a27))


### Bug Fixes

* **deps:** update module github.com/urfave/cli/v3 to v3.9.0 ([#648](https://github.com/icholy/gritz/issues/648)) ([cc74fb9](https://github.com/icholy/gritz/commit/cc74fb9e06317d92ea4508096ddeaf7e5abaec91))
* inject release tag as version at build time ([48df1dd](https://github.com/icholy/gritz/commit/48df1dd37f9aab1762bf00a1a77aa5f16ffce211))
* use the transport onOrgChange to update the org query ([63596c2](https://github.com/icholy/gritz/commit/63596c27ea05eba62a30976a716dbd80c904150b))


### Miscellaneous

* **deps:** update tanstack-router monorepo ([#650](https://github.com/icholy/gritz/issues/650)) ([33959d7](https://github.com/icholy/gritz/commit/33959d7d4aecb862851bb7bbcaf81e0efc61dc79))
* group in-container helpers under a tool namespace ([8d128d0](https://github.com/icholy/gritz/commit/8d128d0ae596ed5536ff5e12401ce40b57dbd25d))
* use gotest.tools assert in mcpswap tests ([#652](https://github.com/icholy/gritz/issues/652)) ([5c4cea1](https://github.com/icholy/gritz/commit/5c4cea1cebff1aea3d67ff3d5f9c5d199c69b060))
* vendor mcpswap single-upstream MCP adapter ([14b5be6](https://github.com/icholy/gritz/commit/14b5be6533b2797302918f7e269107465f63e480))

## [0.16.0](https://github.com/icholy/gritz/compare/v0.15.4...v0.16.0) (2026-05-23)


### Features

* add ?org= query param for deep-link org routing ([#643](https://github.com/icholy/gritz/issues/643)) ([8b1bb2a](https://github.com/icholy/gritz/commit/8b1bb2a1bbcce172a4793407cd07633336aa342d))
* show server version in settings page footer ([#646](https://github.com/icholy/gritz/issues/646)) ([44eb88e](https://github.com/icholy/gritz/commit/44eb88ea39294b612492fa5d3bb592aeb2a71974))


### Bug Fixes

* **deps:** update module github.com/docker/cli to v29.5.0+incompatible ([#625](https://github.com/icholy/gritz/issues/625)) ([807045e](https://github.com/icholy/gritz/commit/807045eee8c68786d1c82214c87777c66bb504af))


### Miscellaneous

* **deps:** update module github.com/matryer/moq to v0.7.1 ([#630](https://github.com/icholy/gritz/issues/630)) ([de997e4](https://github.com/icholy/gritz/commit/de997e4c38f1476d58bfe9ae9d5431ef1b393ef6))
* **deps:** update module github.com/sqlc-dev/sqlc to v1.31.1 ([#631](https://github.com/icholy/gritz/issues/631)) ([7c7b543](https://github.com/icholy/gritz/commit/7c7b543c05dcb9d5db7886f7ffa6fbf3fb55026e))
* **deps:** update module golang.org/x/tools to v0.45.0 ([#632](https://github.com/icholy/gritz/issues/632)) ([d14c826](https://github.com/icholy/gritz/commit/d14c82696dde684c66886f257c7717c27ea4a0f4))
* **deps:** update tailwindcss monorepo to v4.3.0 ([#640](https://github.com/icholy/gritz/issues/640)) ([fe3432d](https://github.com/icholy/gritz/commit/fe3432d1314ce3b6edf538d20d22eeca48fb051a))
* **deps:** update tanstack-query monorepo to v5.100.10 ([#642](https://github.com/icholy/gritz/issues/642)) ([bfd5568](https://github.com/icholy/gritz/commit/bfd55687218a6439d6682c162098a4bd57a6dce4))
* **deps:** update tanstack-router monorepo ([#644](https://github.com/icholy/gritz/issues/644)) ([607b2bf](https://github.com/icholy/gritz/commit/607b2bffed25dcd56873a1f27cbea14216fe6c8e))
* fix linting errors ([08d90dd](https://github.com/icholy/gritz/commit/08d90dd6723a6214d339e6ebad185db3c8d0cbbf))
* remind agents to run pnpm lint on webui changes ([7ec88e2](https://github.com/icholy/gritz/commit/7ec88e2d2c62034f853563ed287ad7e39ffde69a))
* run eslint on webui PRs ([74d79bf](https://github.com/icholy/gritz/commit/74d79bf052b9d59262a2cc347f2018afdfa46812))
* schedule docker/cli updates weekly ([#641](https://github.com/icholy/gritz/issues/641)) ([6bd5ad9](https://github.com/icholy/gritz/commit/6bd5ad92ba6249c90d99cb762734d6f9dd71a27f))
* throttle @typescript/native-preview to weekly updates ([#628](https://github.com/icholy/gritz/issues/628)) ([f205845](https://github.com/icholy/gritz/commit/f20584523651067bcbfe878134a449df711db3ed))
* **webui:** add prettier ([#645](https://github.com/icholy/gritz/issues/645)) ([08b3ab9](https://github.com/icholy/gritz/commit/08b3ab943e8689332e961eb5a172f1250f84a28a))

## [0.15.4](https://github.com/icholy/gritz/compare/v0.15.3...v0.15.4) (2026-05-21)


### Bug Fixes

* return 401 for invalid Bearer tokens ([#624](https://github.com/icholy/gritz/issues/624)) ([de01986](https://github.com/icholy/gritz/commit/de019863e56d5a73da3f44d0b192f991238ab593))


### Miscellaneous

* **deps:** update dependency @typescript/native-preview to v7.0.0-dev.20260514.1 ([#620](https://github.com/icholy/gritz/issues/620)) ([98e6611](https://github.com/icholy/gritz/commit/98e6611ba0965ba347843725e165939a348d8014))

## [0.15.3](https://github.com/icholy/gritz/compare/v0.15.2...v0.15.3) (2026-05-20)


### Bug Fixes

* remove MCP hello middleware that broke n8n clients ([#619](https://github.com/icholy/gritz/issues/619)) ([359bd77](https://github.com/icholy/gritz/commit/359bd77a9ceeea8148840c42c811eaf2469d35fe))
* remove nested code tags from MCP landing page pre blocks ([#617](https://github.com/icholy/gritz/issues/617)) ([bf9c49b](https://github.com/icholy/gritz/commit/bf9c49ba6a54a3225fde8184a3fd9cbb2aabc713))

## [0.15.2](https://github.com/icholy/gritz/compare/v0.15.1...v0.15.2) (2026-05-20)


### Bug Fixes

* scope runner docker operations by runner id ([#615](https://github.com/icholy/gritz/issues/615)) ([63b0f28](https://github.com/icholy/gritz/commit/63b0f289f860d1e296a1ffbae59ceb966ef77945))

## [0.15.1](https://github.com/icholy/gritz/compare/v0.15.0...v0.15.1) (2026-05-20)


### Bug Fixes

* **deps:** update module github.com/docker/cli to v29.4.3+incompatible ([#611](https://github.com/icholy/gritz/issues/611)) ([7f8c513](https://github.com/icholy/gritz/commit/7f8c513c5d83060a9cfeee6c871e9b886b331e70))
* move agent unix socket to /gritz.sock ([#614](https://github.com/icholy/gritz/issues/614)) ([f90ad22](https://github.com/icholy/gritz/commit/f90ad22df40db5146855d0de47814288f8b79d20))


### Miscellaneous

* **deps:** update dependency @types/node to v24.12.4 ([#609](https://github.com/icholy/gritz/issues/609)) ([236f973](https://github.com/icholy/gritz/commit/236f97305dea3da404a9fa9be37b52ebe833d87e))
* **deps:** update dependency @typescript/native-preview to v7.0.0-dev.20260512.1 ([#612](https://github.com/icholy/gritz/issues/612)) ([5762cc5](https://github.com/icholy/gritz/commit/5762cc56ffd4d8a9cee583fb7883f84d7216977b))
* **deps:** update dependency @typescript/native-preview to v7.0.0-dev.20260513.1 ([#613](https://github.com/icholy/gritz/issues/613)) ([00d81b1](https://github.com/icholy/gritz/commit/00d81b11b77a744f14e775195f9b52afcf7354d0))
* **deps:** update dependency tailwind-merge to v3.6.0 ([#606](https://github.com/icholy/gritz/issues/606)) ([58ba3f4](https://github.com/icholy/gritz/commit/58ba3f43e6f73418cd1cccc9a461df72932fb5e9))
* **deps:** update dependency typescript-eslint to v8.59.3 ([#608](https://github.com/icholy/gritz/issues/608)) ([e6cbdfe](https://github.com/icholy/gritz/commit/e6cbdfe17752ce14610554f997519985d7d55798))
* **deps:** update module github.com/bufbuild/buf to v1.69.0 ([#610](https://github.com/icholy/gritz/issues/610)) ([1f0160f](https://github.com/icholy/gritz/commit/1f0160f24a3d25a5901222793eca5f464f581fd9))

## [0.15.0](https://github.com/icholy/gritz/compare/v0.14.1...v0.15.0) (2026-05-18)


### Features

* add CreateGitHubToken RPC for GitHub App installation tokens ([#594](https://github.com/icholy/gritz/issues/594)) ([b8b9c3d](https://github.com/icholy/gritz/commit/b8b9c3dda544f080f09b3dfc734a146111fe148a))
* add git-credential subcommand for GitHub App installation tokens ([#603](https://github.com/icholy/gritz/issues/603)) ([2e0fc6a](https://github.com/icholy/gritz/commit/2e0fc6abb51484e96488f25a210205b836bc922f))


### Bug Fixes

* wire git-credential helper through agent filter and env token ([#605](https://github.com/icholy/gritz/issues/605)) ([dc3369e](https://github.com/icholy/gritz/commit/dc3369e2ef05ebe7eac6932261b79968a9464cc3))


### Miscellaneous

* **deps:** update dependency @vitejs/plugin-react to v5.2.0 ([#599](https://github.com/icholy/gritz/issues/599)) ([595fb8d](https://github.com/icholy/gritz/commit/595fb8d324431324e7e27f0d80ff1cca0ba73e6d))
* **deps:** update dependency eslint-plugin-react-refresh to ^0.5.0 ([#604](https://github.com/icholy/gritz/issues/604)) ([8e6e05e](https://github.com/icholy/gritz/commit/8e6e05e6551fdc16fe68ff484667e7d5a879e792))

## [0.14.1](https://github.com/icholy/gritz/compare/v0.14.0...v0.14.1) (2026-05-18)


### Bug Fixes

* change GitHub App install label to 'Installed' in org settings ([#598](https://github.com/icholy/gritz/issues/598)) ([8d09553](https://github.com/icholy/gritz/commit/8d09553e4daf99691336b9ffbc43b090520db4c5))


### Miscellaneous

* **deps:** update dependency @bufbuild/protoc-gen-es to v2.12.0 ([#592](https://github.com/icholy/gritz/issues/592)) ([021651c](https://github.com/icholy/gritz/commit/021651c28ff811cc198ff5e3efd11876d65a923c))
* **deps:** update dependency @types/node to v24.12.3 ([#595](https://github.com/icholy/gritz/issues/595)) ([f2625ab](https://github.com/icholy/gritz/commit/f2625abd89b62eefece80971a00eeaf102bb02a2))
* **deps:** update dependency @typescript/native-preview to v7.0.0-dev.20260511.1 ([#596](https://github.com/icholy/gritz/issues/596)) ([98d7caf](https://github.com/icholy/gritz/commit/98d7caf14af37e4e86c1e9c6055e88ead7b47671))

## [0.14.0](https://github.com/icholy/gritz/compare/v0.13.2...v0.14.0) (2026-05-17)


### Features

* show GitHub App install state in org settings ([#593](https://github.com/icholy/gritz/issues/593)) ([1489532](https://github.com/icholy/gritz/commit/148953258282b1ea28f54841be1d0f7517b73321))


### Bug Fixes

* check out tag in deploy job so flyctl sees fly.toml ([28abffb](https://github.com/icholy/gritz/commit/28abffbadfb29230cc3ddbb4861589099057b8a0))


### Miscellaneous

* **deps:** update dependency @bufbuild/protobuf to v2.12.0 ([#591](https://github.com/icholy/gritz/issues/591)) ([4209bad](https://github.com/icholy/gritz/commit/4209bad2cb810337cfb4e15765466c46e7ddd401))
* extract driver logic into agent package ([#590](https://github.com/icholy/gritz/issues/590)) ([68d6b37](https://github.com/icholy/gritz/commit/68d6b37f1299b559d7541a3a77e25f645dcb3e27))
* keep failed deploys visible as failures in deployment history ([2f12982](https://github.com/icholy/gritz/commit/2f12982e0251a95ec867b6532909eaba48ebf2f3))
* simplify github setup confirmation screen ([62e58ed](https://github.com/icholy/gritz/commit/62e58edbbf96088485b99a1246c0e55e2f8ea170))

## [0.13.2](https://github.com/icholy/gritz/compare/v0.13.1...v0.13.2) (2026-05-17)


### Bug Fixes

* bump dockerfile go to 1.26 and node to 25 ([c915954](https://github.com/icholy/gritz/commit/c9159541ea5f66acbb6e1c65f9eeaf19d2ba3b30))

## [0.13.1](https://github.com/icholy/gritz/compare/v0.13.0...v0.13.1) (2026-05-17)


### Miscellaneous

* allow any scope in conform conventional commit policy ([a7a57fd](https://github.com/icholy/gritz/commit/a7a57fd6e75e1a008722083dc14ea36e5c18b0c3))
* combine release-please into release.yml, split deploy ([5b38cc4](https://github.com/icholy/gritz/commit/5b38cc4666207005231cd3e9ab12e342902289ff))
* **deps:** update alpine docker tag to v3.23 ([#585](https://github.com/icholy/gritz/issues/585)) ([ff44217](https://github.com/icholy/gritz/commit/ff442173fe1d4d8258dd210fade2e7644543117d))
* **deps:** update dependency @bufbuild/buf to v1.69.0 ([#586](https://github.com/icholy/gritz/issues/586)) ([e97ecb7](https://github.com/icholy/gritz/commit/e97ecb73f721cfb90639ed7296766ebe50193446))
* **deps:** update dependency @typescript/native-preview to v7.0.0-dev.20260510.1 ([#583](https://github.com/icholy/gritz/issues/583)) ([694c435](https://github.com/icholy/gritz/commit/694c43556dea8b2524b9230ddf9c131f51642aad))
* **deps:** update react monorepo ([#584](https://github.com/icholy/gritz/issues/584)) ([eda2420](https://github.com/icholy/gritz/commit/eda2420abc0403ecc51f93998d498de7fd10ebc4))
* drop installation from manifest default_events ([df0a90a](https://github.com/icholy/gritz/commit/df0a90ae9868f35520575b9da9f14807bceac88b))
* group non-release commit types under Miscellaneous in changelog ([4886bee](https://github.com/icholy/gritz/commit/4886bee411be974b2be192682987a5e8db8fedf6))
* let renovate open PRs anytime, limit to 3 concurrent ([27062b7](https://github.com/icholy/gritz/commit/27062b7f64459d49729bfd62c518101626711300))

## [0.13.0](https://github.com/icholy/gritz/compare/v0.12.1...v0.13.0) (2026-05-17)


### Features

* allow driver to submit own runner events via AgentFilter ([#582](https://github.com/icholy/gritz/issues/582)) ([96e41df](https://github.com/icholy/gritz/commit/96e41df372069e3d850be60de85c0f814034b525))
* store GitHub App installation id on org ([#579](https://github.com/icholy/gritz/issues/579)) ([8b1ae59](https://github.com/icholy/gritz/commit/8b1ae59ee171a7673bfc16b407014d7ec6aa7626))


### Bug Fixes

* add sslmode=disable to GRITZ_DATABASE_URL ([5b5116a](https://github.com/icholy/gritz/commit/5b5116a642c39b2bf810cbf21598edee00764a3f))
