# BrainRust extraction and editorial visual review

Run date: 2026-12-02. The final English scripts were analyzed as four independent `analyze_script` requests. All 20 scenes passed (`semantic_manifest.v3`, `status=complete`, zero rejected scenes).

| Video | Important segments | Raw visual proposals |
|---|---:|---:|
| Floyd Mayweather | 348 | 215 |
| Michael Jackson | 285 | 216 |
| Warren Buffett | 394 | 244 |
| Vince McMahon | 365 | 297 |

## Scene extraction

Each list shows the extracted entities and highest-scoring grounded segment windows. Repeated windows overlap; the counts are candidates, not distinct facts. The visual proposal service mainly suggests searches for repeated named entities and marks them `requires_semantic_validation`.

### Floyd Mayweather

#### Scene 1
- Extracted entities: Floyd Mayweather, Mayweather, 1996 Atlanta Olympics, early international platform, bronze medal, expensive cars, cameras.
- Important-segment windows: 74; visual proposals: 55.
- Top segment: “Long before the world called him “Money,” Mayweather was a talented amateur with fast hands, sharp instincts, and a style built around making opponents miss. He won a bronze medal at the 1996 Atlanta Olympics, then turned professional and began building a record that would become one of boxing’s most talked-about.”
- Next segment: “He won a bronze medal at the 1996 Atlanta Olympics, then turned professional and began building a record that would become one of boxing’s most talked-about. As he moved through weight divisions, Mayweather made defense feel exciting.”
- Top visual search suggestions: Money,, Mayweather, Floyd Mayweather, 1996 Atlanta Olympics.
- Selected anchor: Mayweather at the 1996 Atlanta Olympics and his amateur boxing roots.

#### Scene 2
- Extracted entities: Floyd Mayweather, Manny Pacquiao, Mayweather, Pacquiao, 100 million check, 100 million figure, $100 million.
- Important-segment windows: 86; visual proposals: 44.
- Top segment: “After the fight, Mayweather displayed a $100 million check in a photograph that circulated widely. The image looked almost like a prop from the character he had created: a champion holding a huge payment as cameras captured the moment.”
- Next segment: “The Pacquiao event was promoted as a once-in-a-generation meeting. Mayweather entered the ring with an undefeated record, while Pacquiao brought speed, angles, and a huge global following.”
- Top visual search suggestions: $100 million, 2015, Mayweather, Pacquiao.
- Selected anchor: the 2015 Mayweather–Pacquiao fight and the reported $100m check.

#### Scene 3
- Extracted entities: Mayweather, three, two.
- Important-segment windows: 76; visual proposals: 41.
- Top segment: “The two images fed one another and helped make his bouts must-see events for people who followed boxing closely and people who watched only for the occasion. Promotions and business ventures extended that identity beyond fight night. Mayweather worked with his own boxing promotion and used his name to support events, a”
- Next segment: “Mayweather knew how to keep attention on a bout from the first press conference to the final bell. His team used bold language, striking visuals, and carefully timed appearances. The audience might come for the boxing, the personalities, or the spectacle, but all three parts work”
- Top visual search suggestions: Mayweather, complete balance sheet, famous family name, first press conference.
- Selected anchor: building a promotional brand around a boxing career.

#### Scene 4
- Extracted entities: Mayweather, 2017 interview, cameras, trained, 2017.
- Important-segment windows: 50; visual proposals: 40.
- Top segment: “Mayweather has spoken about wanting his children and grandchildren to have opportunities. In a 2017 interview, he described building businesses that he hoped later generations could take to a higher level.”
- Next segment: “Mayweather’s children have grown up with a father whose career plays out in front of cameras. They have seen the rhythms of training camps, major fight nights, press tours, and the public attention that follows a famous athlete.”
- Top visual search suggestions: Mayweather, cameras, trained, major fight nights.
- Selected anchor: a father sharing boxing knowledge with the next generation.

#### Scene 5
- Extracted entities: Floyd Mayweather, Mayweather, cars, Money, five.
- Important-segment windows: 62; visual proposals: 35.
- Top segment: “The public may keep counting purses and cars, but the family’s next chapter will be measured by the work its members decide to do. Mayweather’s later appearances have included exhibitions and public events that keep his name connected to boxing.”
- Next segment: “Floyd Mayweather’s legacy is already layered. In sports, it includes championship titles across five weight classes, an undefeated professional record, and a style that forced opponents to solve a defensive puzzle.”
- Top visual search suggestions: Floyd Mayweather, cars, Money, new event renews interest.
- Selected anchor: a legacy extending beyond the ring.

### Michael Jackson

#### Scene 1
- Extracted entities: Katherine Jackson, Michael Jackson, Bigi, Michael, Paris, Prince, 2009.
- Important-segment windows: 44; visual proposals: 39.
- Top segment: “His own household included three children: Prince, Paris, and Bigi. They were young when their father died, and their grandmother Katherine Jackson became an important figure in their early life.”
- Next segment: “Jackson’s family was large and public, with siblings and their children often appearing in entertainment coverage. His own household included three children: Prince, Paris, and Bigi. They were young when their father died, and their grandmother Katherine Jackson became an importa”
- Top visual search suggestions: Michael Jackson, Katherine Jackson, Prince, Paris.
- Selected anchor: music and estate continuing after the artist's death.

#### Scene 2
- Extracted entities: Katherine Jackson, Michael Jackson, Michael Jackson Family Trust, Michael, 2021 tax-court, Public reporting, document.
- Important-segment windows: 62; visual proposals: 46.
- Top segment: “Michael Jackson signed his last will in 2002. The document directed his estate to the Michael Jackson Family Trust, rather than listing every asset as a direct gift to a relative.”
- Next segment: “The document directed his estate to the Michael Jackson Family Trust, rather than listing every asset as a direct gift to a relative. Public reporting at the time described a plan in which the trust would benefit his mother, his three children, and charitable organizations.”
- Top visual search suggestions: Michael Jackson, Katherine Jackson, Michael, document.
- Selected anchor: the will and family trust documents.

#### Scene 3
- Extracted entities: Michael Jackson, Jackson’s extended family, striking dollar amount, $100 million, 100 million, 2016 lawsuit, 2016.
- Important-segment windows: 50; visual proposals: 40.
- Top segment: “A lawsuit involving a relative, a trust beneficiary, or a business partner could produce a headline with a striking dollar amount. One story from 2016, for example, involved three of Michael’s nephews suing a tabloid and seeking $100 million in damages.”
- Next segment: “Jackson’s relatives appeared in biographies, court stories, television interviews, and social media posts. A lawsuit involving a relative, a trust beneficiary, or a business partner could produce a headline with a striking dollar amount. One story from 2016, for example, involved”
- Top visual search suggestions: $100 million, 2016, Michael Jackson, family member’s legal action.
- Selected anchor: an estate catalogue whose value evolves over time.

#### Scene 4
- Extracted entities: Michael Jackson, Paris Jackson, Bigi, Paris, Prince, 2026 filing shows, 600 million request.
- Important-segment windows: 79; visual proposals: 44.
- Top segment: “In November 2026, Paris Jackson asked a Los Angeles court for a preliminary transfer of $600 million into a family trust shared with her brothers, Prince and Bigi. The request brought the estate back into headlines and showed that the administration of Michael Jackson’s legacy remained an active legal issue seventeen y”
- Next segment: “In November 2026, Paris Jackson asked a Los Angeles court for a preliminary transfer of $600 million into a family trust shared with her brothers, Prince and Bigi. The request brought the estate back into headlines and showed that the administration of Michael Jackson’s legacy re”
- Top visual search suggestions: Paris Jackson, Michael Jackson, Prince, Bigi.
- Selected anchor: Paris Jackson's 2026 court filing concerning the family trust.

#### Scene 5
- Extracted entities: Katherine Jackson, Michael Jackson, Bigi, Prince.
- Important-segment windows: 50; visual proposals: 47.
- Top segment: “Paris has pursued creative work, Prince has supported charity and film projects, and Bigi has kept away from much of the spotlight. Their choices show that children can inherit a famous name and still shape independent lives. Katherine Jackson’s role in the family’s story also reflects the personal side of the estate.”
- Next segment: “They have each taken different paths. Paris has pursued creative work, Prince has supported charity and film projects, and Bigi has kept away from much of the spotlight.”
- Top visual search suggestions: Prince, Bigi, Michael Jackson, Katherine Jackson.
- Selected anchor: music, family, and charitable legacy.

### Warren Buffett

#### Scene 1
- Extracted entities: Greg Abel, Warren Buffett, Buffett, December 1, 2026, $158 billion, 158 billion, American business.
- Important-segment windows: 81; visual proposals: 51.
- Top segment: “On December 1, 2026, Berkshire Hathaway announced that Buffett had died at age ninety-six. The news closed a remarkable chapter in American business and opened a new one for the company and his family. Greg Abel had already become Berkshire’s chief executive, while Buffett’s three adult children had a role in his long-”
- Next segment: “The news closed a remarkable chapter in American business and opened a new one for the company and his family. Greg Abel had already become Berkshire’s chief executive, while Buffett’s three adult children had a role in his long-term charitable plans.”
- Top visual search suggestions: Warren Buffett, Greg Abel, Buffett, Omaha.
- Selected anchor: Buffett's investing roots in Omaha.

#### Scene 2
- Extracted entities: Bill & Melinda Gates Foundation, Susan Thompson Buffett Foundation, Buffett, 66 billion worth, December 31, 2034, $66 billion, 99 percent.
- Important-segment windows: 83; visual proposals: 48.
- Top segment: “Each year, Berkshire announced gifts that could be valued in billions of dollars, with the share price affecting the total. By the summer of 2026, the Associated Press reported that Buffett had given away about $66 billion worth of Berkshire shares.”
- Next segment: “In July 2026, Buffett released a new plan for his remaining Berkshire shares. He said they would be donated to four charitable foundations by December 31, 2034.”
- Top visual search suggestions: $66 billion, 2026, Buffett, Berkshire.
- Selected anchor: long-term philanthropy and planned share donations.

#### Scene 3
- Extracted entities: Howard Buffett, Peter Buffett, Susan Alice, Susan Thompson, Warren Buffett, Buffett, Howard.
- Important-segment windows: 66; visual proposals: 47.
- Top segment: “Buffett described his children as thoughtful people who had spent decades learning how to give. His 2026 plan places them at the center of decisions about his remaining Berkshire shares.”
- Next segment: “Susan Alice has supported early childhood education and community programs. Howard Buffett has focused on food security, agriculture, and conservation.”
- Top visual search suggestions: Warren Buffett, Susan Thompson, Susan Alice, Howard Buffett.
- Selected anchor: three adult children directing charitable grants through foundations.

#### Scene 4
- Extracted entities: Warren Buffett, Buffett, $158 billion, $162 billion, 158 billion, 162 billion, Berkshire Hathaway.
- Important-segment windows: 84; visual proposals: 56.
- Top segment: “The value of Warren Buffett’s fortune changed with Berkshire Hathaway’s share price. Most published estimates placed it around $158 billion to $162 billion near the time of his death, although rankings use different methods and update at different moments.”
- Next segment: “Buffett’s wealth was heavily associated with shares in a public company, so the value could move whenever the market moved. Berkshire Hathaway itself was worth far more than Buffett’s personal holdings.”
- Top visual search suggestions: Warren Buffett, Buffett, net-worth, collective value investors assigned.
- Selected anchor: market value changing with Berkshire share prices.

#### Scene 5
- Extracted entities: Greg Abel, Howard Buffett, Warren Buffett, Abel, Buffett, 2026 announcement, Berkshire Hathaway.
- Important-segment windows: 80; visual proposals: 42.
- Top segment: “Warren Buffett’s passing marked the end of an era at Berkshire Hathaway, but the company had prepared for a leadership transition. Greg Abel had taken over as chief executive, while Buffett’s son Howard became nonexecutive chairman in September 2026.”
- Next segment: “The figure attached to Buffett’s name may dominate headlines, but the lasting story will be what his family chooses to build with the resources he set aside for giving. Howard Buffett’s new role as Berkshire’s nonexecutive chairman gives the family another connection to the compa”
- Top visual search suggestions: Warren Buffett, Greg Abel, Howard Buffett, Buffett.
- Selected anchor: business succession and charitable foundations carrying forward.

### Vince McMahon

#### Scene 1
- Extracted entities: Jess McMahon, Vince McMahon, Vincent J. McMahon, McMahon, Shane, Stephanie, World Wrestling Entertainment.
- Important-segment windows: 84; visual proposals: 61.
- Top segment: “Vince and Linda McMahon’s children, Shane and Stephanie, became involved in WWE at different times. Stephanie performed on screen and later held executive positions.”
- Next segment: “Vince and Linda McMahon’s children, Shane and Stephanie, became involved in WWE at different times. Stephanie performed on screen and later held executive positions. Shane worked in the business and also appeared as a performer.”
- Top visual search suggestions: Jess McMahon, Vincent J. McMahon, Stephanie, Shane.
- Selected anchor: a regional wrestling promotion becoming a national spectacle.

#### Scene 2
- Extracted entities: Linda McMahon, Shane McMahon, Stephanie McMahon, Linda, Shane, Stephanie, Vince.
- Important-segment windows: 76; visual proposals: 51.
- Top segment: “Linda, Stephanie, and Shane were visible in very different settings. Linda often represented the company in business and public life; Stephanie became a central performer and executive; Shane was known for daring matches and business ventures.”
- Next segment: “Linda, Stephanie, and Shane each built identities beyond their relationship to Vince. For fans, that is part of the appeal: the McMahons were not only owners in a boardroom, but characters whose lives and decisions became part of the entertainment they helped produce. Linda, Step”
- Top visual search suggestions: Stephanie McMahon, WWE, Linda McMahon, Shane McMahon.
- Selected anchor: Linda, Stephanie, and Shane in different WWE roles.

#### Scene 3
- Extracted entities: Stephanie McMahon, Vince McMahon, TKO Group Holdings, private map, Public SEC, documents, map.
- Important-segment windows: 73; visual proposals: 71.
- Top segment: “A major change came in 2023, when WWE combined with Endeavor’s sports and entertainment businesses to form TKO Group Holdings. The new company brought WWE and the UFC under one corporate umbrella.”
- Next segment: “TKO’s public filings in 2026 continued to discuss share transactions involving Vince McMahon. The company’s reporting provides a dated record of business activity, not a private map of family estate arrangements.”
- Top visual search suggestions: WWE, UFC, Vince McMahon, Stephanie McMahon.
- Selected anchor: WWE joining TKO and the corporate transition.

#### Scene 4
- Extracted entities: Linda, Shane, Stephanie, Vince, The McMahon story, camera, TKO.
- Important-segment windows: 82; visual proposals: 53.
- Top segment: “WWE made the McMahon family unusually visible. Vince appeared as a powerful authority figure; Stephanie and Shane became on-screen personalities; Linda was recognized as a senior executive and public figure.”
- Next segment: “Vince’s role changed after he left TKO, and the company’s current leadership is separate from the family’s long history. The public has followed updates about his business interests and legal matters, while WWE and TKO continued producing events.”
- Top visual search suggestions: WWE, TKO, Stephanie, Shane.
- Selected anchor: WWE as live entertainment and family performance.

#### Scene 5
- Extracted entities: Vince McMahon, Linda, Shane, Stephanie, TKO Group Holdings, SEC, UFC.
- Important-segment windows: 50; visual proposals: 61.
- Top segment: “Linda, Stephanie, and Shane each played a part in the family’s public and business story. Linda moved into public service; Stephanie spent decades in performance and executive work; Shane combined wrestling appearances with business projects.”
- Next segment: “The business later became part of TKO Group Holdings, where it sits alongside the UFC and other sports properties. Linda, Stephanie, and Shane each played a part in the family’s public and business story. Linda moved into public service; Stephanie spent decades in performance and”
- Top visual search suggestions: TKO Group Holdings, UFC, Vince McMahon, Linda.
- Selected anchor: the company continuing beyond its founder.

