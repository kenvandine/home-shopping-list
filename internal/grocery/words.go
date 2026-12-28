package grocery

import "strings"

var decisive = map[string]string{
	"frozen": "frozen", "canned": "pantry", "tinned": "pantry", "dried": "pantry",
	"dog": "pets", "cat": "pets", "puppy": "pets", "kitten": "pets", "pet": "pets",
}

// known maps keys, as made by Key, to sections.
var known = func() map[string]string {
	m := map[string]string{}
	for section, list := range vocabulary {
		for _, name := range strings.Split(list, ",") {
			m[Key(name)] = section
		}
	}
	return m
}()

var vocabulary = map[string]string{
	"produce": `apple,apricot,artichoke,arugula,asparagus,aubergine,avocado,banana,basil,bean sprouts,beet,beetroot,
		bell pepper,berries,blackberry,blueberry,bok choy,broccoli,brussels sprouts,butternut squash,cabbage,cantaloupe,
		carrot,cauliflower,celery,chard,cherry,chilli,chili pepper,chives,cilantro,clementine,coriander,corn on the cob,
		courgette,cranberry,cucumber,dill,eggplant,fennel,fig,fruit,garlic,ginger,grape,grapefruit,green beans,green onion,
		herbs,honeydew,jalapeno,jalapeño,kale,kiwi,leek,lemon,lemongrass,lettuce,lime,mandarin,mango,melon,mint,mushroom,
		nectarine,okra,onion,orange,oregano,papaya,parsley,parsnip,peach,pear,pepper,pineapple,plum,pomegranate,potato,
		pumpkin,radish,raspberry,rhubarb,romaine,rosemary,sage,salad,scallion,shallot,snap peas,spinach,spring onion,
		sprout,squash,strawberry,sweet potato,sweetcorn,tangerine,thyme,tomato,turnip,vegetables,veggies,watercress,
		watermelon,yam,zucchini,pea,corn,flowers,tofu`,
	"bakery": `bagel,baguette,bread,breadstick,brioche,bun,cake,ciabatta,croissant,crumpet,danish,donut,doughnut,
		english muffin,flatbread,focaccia,loaf,muffin,naan,pastry,pie,pita,roll,rye,scone,sourdough,tortilla,wrap,
		hot dog buns,hamburger buns,burger buns`,
	"meat": `bacon,beef,bratwurst,burger,chicken,chorizo,clam,cod,crab,deli meat,duck,fish,gammon,ground beef,
		haddock,halibut,ham,hot dog,lamb,lobster,lunch meat,meat,meatball,mince,mussel,pepperoni,pork,prawn,prosciutto,
		pulled pork,ribs,salami,salmon,sausage,scallop,shrimp,steak,tilapia,trout,turkey,veal,fresh tuna`,
	"dairy": `butter,buttermilk,brie,cheddar,cheese,cottage cheese,cream,cream cheese,creme fraiche,custard,egg,feta,
		ghee,goat cheese,gouda,greek yogurt,half and half,halloumi,kefir,margarine,milk,almond milk,oat milk,soy milk,
		mozzarella,parmesan,provolone,ricotta,sour cream,string cheese,swiss,yoghurt,yogurt,creamer`,
	"pantry": `almond,applesauce,baked beans,baking powder,baking soda,balsamic,barley,bbq sauce,beans,bay leaf,
		black beans,black pepper,bouillon,breadcrumb,broth,brown sugar,cashew,cayenne,cereal,chia seed,chickpea,
		chili powder,cinnamon,coconut milk,coconut oil,cornflour,cornmeal,cornstarch,couscous,cumin,curry,
		curry paste,evaporated milk,condensed milk,flour,garlic powder,gelatin,granola,gravy,honey,hot sauce,hummus,jam,
		jelly,ketchup,lentil,macaroni,maple syrup,marinara,mayo,mayonnaise,molasses,muesli,mustard,noodle,nutella,
		nutmeg,nuts,oat,oatmeal,oil,olive,olive oil,onion powder,panko,paprika,passata,pasta,peanut butter,almond butter,
		pecan,pesto,pickle,pine nuts,popcorn kernels,quinoa,raisin,ramen,relish,rice,salad dressing,dressing,salsa,salt,
		sauce,seasoning,sesame seed,soup,soy sauce,spaghetti,spice,sriracha,stock,sugar,syrup,taco shells,tahini,tinfoil,
		tomato paste,tomato puree,chopped tomatoes,diced tomatoes,tuna,turmeric,vanilla,vanilla extract,vinegar,walnut,
		worcestershire,yeast,pancake mix,cake mix,pizza dough,pizza sauce,chicken stock cubes,peppercorn`,
	"snacks": `biscuit,brownie,candy,cheese puffs,chips,chocolate,cookie,cracker,crisps,dip,fruit snacks,granola bar,
		gum,jerky,marshmallow,mints,nachos,peanut,pistachio,popcorn,potato chips,pretzel,protein bar,snacks,sweets,
		tortilla chips,trail mix,chocolate chips`,
	"drinks": `ale,apple cider,beer,bourbon,champagne,cider,coffee,coffee beans,coke,cola,drinks,energy drink,espresso,
		gatorade,gin,ginger ale,iced tea,juice,kombucha,lemonade,pepsi,prosecco,rum,seltzer,soda,sparkling water,sprite,
		tea,tea bags,tequila,tonic,tonic water,vodka,water,whiskey,whisky,wine,hot chocolate,ginger beer,root beer`,
	"frozen": `fish fingers,fish sticks,french fries,fries,frozen yogurt,gelato,hash browns,ice,ice cream,ice cube,
		ice lolly,ice pop,pizza,popsicle,sorbet,tater tots,waffle,edamame,pot stickers,ice cream sandwich`,
	"household": `air freshener,aluminium foil,aluminum foil,baking paper,battery,bin bag,bin liner,bleach,broom,candle,
		cling film,detergent,dish soap,dishwasher pods,dishwasher tablets,dishwasher salt,dryer sheets,fabric softener,
		foil,garbage bags,kitchen roll,laundry detergent,laundry pods,light bulb,matches,napkin,paper plates,paper towel,
		parchment paper,plastic wrap,sandwich bags,sponge,toilet cleaner,toilet paper,toilet roll,trash bags,
		washing up liquid,wax paper,window cleaner,ziploc,ziploc bags,freezer bags,coffee filters,all purpose cleaner,
		cleaner,wipes,gloves,tape,paper`,
	"personal": `aspirin,baby wipes,bandage,band aid,body wash,conditioner,contact solution,cotton balls,cotton swabs,
		dental floss,deodorant,diaper,floss,hair spray,hand soap,ibuprofen,lip balm,lotion,makeup,medicine,moisturizer,
		mouthwash,nappies,pads,paracetamol,plasters,q tips,razor,razor blades,shampoo,shaving cream,soap,sunscreen,tampon,
		tissues,toothbrush,toothpaste,tylenol,vitamin,cough drops,baby formula,formula,baby food,shower gel`,
	"pets": `bird seed,kibble,litter,cat litter,cat food,dog food,dog treats,kitty litter,poop bags`,
}
